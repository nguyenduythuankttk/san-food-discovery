import json
from pathlib import Path
import tempfile
import unittest
from types import SimpleNamespace
from unittest.mock import patch
import backup_restore as br
from backup_restore import FILES, digest, verify


class BackupVerification(unittest.TestCase):
    def setUp(self):
        self.args = SimpleNamespace(mysql='mysql', mongo='mongo', api='api', ai='ai',
                                    web='web', mongo_db='app')

    @patch('backup_restore.run')
    def test_old_runtime_never_contacts_docker(self, docker):
        with patch.object(br.sys, 'version_info', (3, 9)):
            with self.assertRaisesRegex(SystemExit, '3.11'):
                br.backup(self.args)
        docker.assert_not_called()

    @patch('backup_restore.run')
    def test_recovery_checks_optional_web_before_contacting_docker(self, docker):
        for name in ('mysql', 'mongo', 'api', 'ai'):
            setattr(self.args, name, 'pbl4-recovery-' + name)
        with self.assertRaisesRegex(ValueError, 'isolated'):
            br.preflight(self.args, recovery=True)
        docker.assert_not_called()

    @patch('backup_restore.run')
    def test_missing_volume_does_not_stop_services(self, docker):
        with patch.object(br, 'output', side_effect=['true'] * 5 + ['[]']):
            with self.assertRaisesRegex(ValueError, 'mount'):
                br.backup(self.args)
        self.assertEqual([call.args[0][0] for call in docker.call_args_list], ['image'])

    @patch('backup_restore.run')
    def test_dump_failure_restarts_only_running_services(self, docker):
        with tempfile.TemporaryDirectory() as tmp, patch.object(br, 'preflight', return_value=['api']), \
                patch.object(br, 'mysql', side_effect=RuntimeError('failed')):
            self.args.directory = Path(tmp) / 'backup'
            with self.assertRaisesRegex(RuntimeError, 'failed'):
                br.backup(self.args)
            self.assertEqual([c.args[0] for c in docker.call_args_list], [['stop', 'api'], ['start', 'api']])
            self.assertFalse((self.args.directory / 'manifest.json').exists())

    def test_corrupt_and_missing_archives_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for name in FILES:
                (root / name).write_bytes(b'fixture')
            manifest = {'format': 1, 'files': {name: digest(root / name) for name in FILES}}
            (root / 'manifest.json').write_text(json.dumps(manifest))
            self.assertEqual(manifest, verify(root))
            (root / FILES[0]).write_bytes(b'corrupted')
            with self.assertRaises(ValueError):
                verify(root)
            (root / FILES[0]).unlink()
            with self.assertRaises(ValueError):
                verify(root)

    def test_partial_manifest_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'manifest.json').write_text('{"format":1,"files":{}}')
            with self.assertRaises(ValueError):
                verify(root)


if __name__ == '__main__':
    unittest.main()
