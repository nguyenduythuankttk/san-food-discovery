from datetime import date, timedelta
import fcntl
import json
import os
from pathlib import Path
import signal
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
            self.assertEqual([c.args[0] for c in docker.call_args_list], [['stop', 'api'], ['restart', 'api']])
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

    @patch('backup_restore.run')
    def test_stop_signals_restart_services(self, docker):
        # launchd / cron tắt script giữa chừng (tắt máy, đăng xuất), hoặc đóng cửa sổ terminal: không được để API tắt luôn
        for sig in (signal.SIGTERM, signal.SIGHUP):
            self.addCleanup(signal.signal, sig, signal.signal(sig, lambda *_: None))
        for sig in (signal.SIGTERM, signal.SIGHUP):
            docker.reset_mock()
            with self.subTest(sig=sig), tempfile.TemporaryDirectory() as tmp, \
                    patch.object(br, 'preflight', return_value=['api']), \
                    patch.object(br, 'mysql', side_effect=lambda *_a, **_k: os.kill(os.getpid(), sig)), \
                    patch.object(br.sys, 'argv', ['x', 'backup', tmp + '/b', '--mysql', 'mysql', '--mongo', 'mongo',
                                                  '--api', 'api', '--ai', 'ai', '--mongo-db', 'app']):
                with self.assertRaises(SystemExit):
                    br.main()
                self.assertEqual([c.args[0] for c in docker.call_args_list], [['stop', 'api'], ['restart', 'api']])

    @patch('backup_restore.run')
    def test_daily_failure_leaves_no_partial_copy_and_keeps_old_ones(self, docker):
        with tempfile.TemporaryDirectory() as tmp, patch.object(br, 'preflight', return_value=['api']), \
                patch.object(br, 'mysql', side_effect=RuntimeError('failed')):
            self.args.directory = Path(tmp)
            for i in range(30):
                self.complete(Path(tmp), f'202611{i + 1:02d}-0330')
            with self.assertRaisesRegex(RuntimeError, 'failed'):
                br.daily(self.args)
            self.assertEqual(len(list(Path(tmp).iterdir())), 30)

    @patch('backup_restore.run')
    def test_daily_keeps_a_good_copy_when_only_the_restart_fails(self, docker):
        docker.side_effect = lambda cmd, **_k: (_ for _ in ()).throw(br.subprocess.CalledProcessError(1, cmd)) if cmd[0] == 'restart' else None
        write = lambda *_a, stdout, **_k: stdout.write(b'x')
        with tempfile.TemporaryDirectory() as tmp, patch.object(br, 'preflight', return_value=['api']), \
                patch.object(br, 'mysql', side_effect=write), patch.object(br, 'mongo', side_effect=write), \
                patch.object(br, 'volume', side_effect=write), patch.object(br, 'prune') as prune:
            self.args.directory = Path(tmp)
            with self.assertRaises(br.subprocess.CalledProcessError):  # cron vẫn phải thấy lỗi
                br.daily(self.args)
            verify(self.args.directory)
            prune.assert_called_once()

    @patch('backup_restore.run')
    def test_second_run_stops_before_touching_anything(self, docker):
        with open(br.__file__) as other, tempfile.TemporaryDirectory() as tmp, \
                patch.object(br, 'preflight') as preflight, \
                patch.object(br.sys, 'argv', ['x', 'daily', tmp, '--mysql', 'mysql', '--mongo', 'mongo',
                                              '--api', 'api', '--ai', 'ai', '--mongo-db', 'app']):
            self.addCleanup(signal.signal, signal.SIGTERM, signal.getsignal(signal.SIGTERM))
            self.addCleanup(signal.signal, signal.SIGHUP, signal.getsignal(signal.SIGHUP))
            fcntl.flock(other, fcntl.LOCK_EX)
            with self.assertRaisesRegex(SystemExit, 'running'):
                br.main()
            preflight.assert_not_called()
            docker.assert_not_called()
            self.assertEqual(list(Path(tmp).iterdir()), [])

    def complete(self, root, name):
        (root / name).mkdir()
        (root / name / 'manifest.json').write_text('{}')

    def test_daily_keeps_seven_days_and_four_weeks(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'store'
            root.mkdir()
            for i in range(53):  # 01/11 -> 23/12/2026 (thứ Tư)
                self.complete(root, f'{date(2026, 12, 23) - timedelta(i):%Y%m%d}-0330')
            self.complete(root, '20261223-0100')  # cùng ngày: giữ bản mới nhất
            # không phải bản nó tạo xong: không đụng vào
            self.complete(root, 'backup-20261101')
            (root / '20261101-0000').mkdir()
            self.complete(Path(tmp), 'ngoai')
            (root / '20261102-0000').symlink_to(Path(tmp) / 'ngoai')
            br.prune(root)
            self.assertEqual(sorted(d.name for d in root.iterdir()), sorted(
                [f'202612{d}-0330' for d in (17, 18, 19, 20, 21, 22, 23)] + ['20261213-0330', '20261206-0330']
                + ['backup-20261101', '20261101-0000', '20261102-0000']))
            self.assertTrue((Path(tmp) / 'ngoai' / 'manifest.json').exists())

    def test_partial_manifest_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'manifest.json').write_text('{"format":1,"files":{}}')
            with self.assertRaises(ValueError):
                verify(root)


if __name__ == '__main__':
    unittest.main()
