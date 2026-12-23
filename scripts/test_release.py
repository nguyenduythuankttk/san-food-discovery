"""Offline release checks. Use a synthetic Compose environment, never read the operator's .env."""
from pathlib import Path
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ET

ROOT = Path(__file__).resolve().parents[1]


class Release(unittest.TestCase):
    def test_handoff(self):
        names = set(subprocess.check_output(['git', 'ls-files', '-z'], cwd=ROOT, text=True).split('\0'))
        for path in (
            'Mobile/app-v2/src/main/res/xml/data_extraction_rules.xml', 'Server/internal/auth/google.go',
            'Web/js/shared/redirect.js', 'Web/scripts/browser-smoke.mjs', 'scripts/backup_restore.py',
            'scripts/test_backup_restore.py', 'Mobile/app-v2/src/release/AndroidManifest.xml',
            'Server/config/production.go', 'scripts/recovery_drill.py', 'docs/phuc-hoi-du-lieu.md',
        ):
            self.assertTrue(path in names, 'Not tracked by Git: ' + path)
            self.assertTrue((ROOT / path).is_file(), path)
        self.assertFalse(any(p.startswith(('train/', 'outputs/', 'backups/')) for p in names))

    def test_pins(self):
        ci = (ROOT / '.github/workflows/ci.yml').read_text()
        for file in (ROOT / '.github/workflows').glob('*.yml'):
            text = file.read_text()
            self.assertIn('permissions:\n  contents: read', text)
            uses = re.findall(r'\buses:\s*(\S+)', text)
            self.assertTrue(uses)
            for action in uses:
                self.assertRegex(action, r'@[a-f0-9]{40}$')
            for image in re.findall(r'\bghcr\.io/\S+', text):
                self.assertRegex(image, r'@sha256:[a-f0-9]{64}$')
        inputs = [ci, (ROOT / 'docker-compose.yml').read_text()]
        inputs += [(ROOT / d / 'Dockerfile').read_text() for d in ('Server', 'Web', 'AI/ai-service')]
        for text in inputs:
            images = re.findall(r'(?m)^\s*(?:image:|FROM)\s+(\S+)', text)
            self.assertTrue(images)
            for image in images:
                self.assertRegex(image, r'@sha256:[a-f0-9]{64}$')
        for file in ('AI/ai-service/requirements.txt', 'AI/ai-service/requirements-headless.txt',
                     'AI/tools/requirements.txt', 'scripts/requirements-ci.txt'):
            data = (ROOT / file).read_text()
            self.assertIn('--require-hashes', data)
            self.assertIn('--only-binary :all:', data)
            entries = [line for line in data.replace(chr(92) + '\n', '').splitlines()
                       if line.strip() and not line.lstrip().startswith(('#', '--'))]
            self.assertTrue(entries)
            for line in entries:
                self.assertRegex(line, r'^[\w.-]+==\S+ .*--hash=sha256:[a-f0-9]{64}')

    def test_production_compose(self):
        with tempfile.TemporaryDirectory() as root:
            cmd = ['docker', 'compose']
            for filename in ('docker-compose.yml', 'docker-compose.production.yml'):
                shutil.copyfile(ROOT / filename, Path(root) / filename)
                cmd += ['-f', filename]
            env = {k: os.environ[k] for k in ('PATH', 'HOME') if k in os.environ}
            env.update({k: 'fixture' for k in ('MYSQL_ROOT_PASSWORD', 'DB_NAME', 'DB_USER', 'DB_PASSWORD',
                        'MONGO_USER', 'MONGO_PASSWORD', 'MONGO_APP_URI', 'MONGO_DB', 'JWT_SECERT',
                        'SMTP_HOST', 'SMTP_FROM', 'ADMIN_WEB_URL', 'VITE_API_URL', 'AI_INTERNAL_KEY')})
            config = subprocess.check_output(cmd + ['--profile', '*', 'config', '--format', 'json'],
                                             cwd=root, env=env, text=True)
            services = json.loads(config)['services']
            self.assertEqual(set(services), {'api', 'web', 'mysql', 'mongo', 'ai'})
            # mặc định Docker giữ log không giới hạn: đầy đĩa thì database dừng
            for name, service in services.items():
                self.assertLessEqual({'max-size', 'max-file'}, set(service.get('logging', {}).get('options', {})), name)
            for name in ('mysql', 'mongo', 'ai'):
                self.assertFalse(services[name].get('ports'))
            for name in ('api', 'web'):
                self.assertEqual([p.get('host_ip') for p in services[name]['ports']], ['127.0.0.1'])
            api = services['api']['environment']
            self.assertEqual(api['PBL4_ENV'], 'production')
            self.assertEqual(api['COOKIE_SECURE'], 'true')
            self.assertEqual(api['MONGO_URI'], env['MONGO_APP_URI'])
            self.assertEqual(api['ADMIN_TOTP_REQUIRED'], 'true')
            self.assertTrue(api['TRUSTED_PROXIES'])
            for name in ('api', 'ai'):
                self.assertEqual(services[name]['environment']['AI_INTERNAL_KEY'], env['AI_INTERNAL_KEY'])
            self.assertTrue(set(api).isdisjoint({'MYSQL_ROOT_PASSWORD', 'MONGO_PASSWORD', 'NGROK_AUTHTOKEN'}))
            self.assertEqual(api['MONGO_USER'], env['MONGO_USER'])  # server so để từ chối tài khoản toàn quyền
            # không tự nạp dữ liệu demo (tài khoản quản trị, khoá máy quét) khi DB còn trống
            for name in ('mysql', 'mongo'):
                self.assertEqual([v['type'] for v in services[name]['volumes']], ['volume'], name)
            self.assertEqual(services['web']['build']['args']['PBL4_ENV'], 'production')


class AndroidRelease(unittest.TestCase):
    def test_packaged_manifest(self):
        path = ROOT / 'Mobile/app-v2/build/intermediates/packaged_manifests/release'
        manifests = list(path.glob('*/AndroidManifest.xml'))
        self.assertEqual(len(manifests), 1)
        app = ET.parse(manifests[0]).find('application')
        android = '{http://schemas.android.com/apk/res/android}'
        for key in ('allowBackup', 'usesCleartextTraffic', 'fullBackupContent'):
            self.assertEqual(app.get(android + key), 'false', key)
        self.assertNotEqual(app.get(android + 'debuggable'), 'true')
        self.assertEqual(app.get(android + 'dataExtractionRules'), '@xml/data_extraction_rules')
        self.assertFalse(any('DebugScreensActivity' in a.get(android+'name', '') for a in app.findall('activity')))


if __name__ == '__main__':
    suite = AndroidRelease if '--android' in sys.argv else Release
    result = unittest.TextTestRunner().run(unittest.defaultTestLoader.loadTestsFromTestCase(suite))
    sys.exit(not result.wasSuccessful())
