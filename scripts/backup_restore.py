#!/usr/bin/env python3
"""Backup/verify/restore MySQL, MongoDB, local uploads and AI data. See docs/phuc-hoi-du-lieu.md."""
import argparse
from datetime import datetime
import hashlib
import json
from pathlib import Path
import re
import shutil
import signal
import subprocess
import sys
import time
try:
    import fcntl
except ImportError:  # Windows: no lock, run one backup at a time
    fcntl = None

FILES = ('mysql.sql', 'mongo.archive.gz', 'uploads.tar.gz', 'ai_data.tar.gz')
HELPER = 'alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f'


def check_runtime():
    if sys.version_info < (3, 11) or not callable(getattr(hashlib, 'file_digest', None)):
        raise SystemExit('Python 3.11+ with hashlib.file_digest required. Use python3.12 scripts/backup_restore.py')


def run(args, **kwargs):
    return subprocess.run(['docker', *args], check=True, **kwargs)


def output(args):
    return run(args, stdout=subprocess.PIPE).stdout.decode().strip()


def digest(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def verify(directory):
    check_runtime()
    index = directory / 'manifest.json'
    if directory.is_symlink() or index.is_symlink() or not index.is_file():
        raise ValueError('Missing or unsafe backup manifest')
    manifest = json.loads(index.read_text())
    if (not isinstance(manifest, dict) or manifest.get('format') != 1
            or not isinstance(manifest.get('files'), dict) or set(manifest['files']) != set(FILES)):
        raise ValueError('Unknown/incomplete backup manifest')
    for name in FILES:
        path = directory / name
        if path.is_symlink() or not path.is_file() or not path.stat().st_size or digest(path) != manifest['files'][name]:
            raise ValueError(f'Checksum failed: {name}')
    return manifest


def preflight(args, *, recovery=False):
    check_runtime()
    names = [args.mysql, args.mongo, args.api, args.ai]
    if args.web is not None:
        names.append(args.web)
    if len(set(names)) != len(names) or any(not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_.-]*', n) for n in names):
        raise ValueError('Use distinct Docker container names')
    if recovery and any(not n.startswith('pbl4-recovery-') for n in names):
        raise ValueError('Restore only supports isolated containers named pbl4-recovery-*')
    if not recovery and (not args.mongo_db or args.mongo_db.lower() in {'admin', 'local', 'config'}
                         or args.mongo_db.startswith('-')):
        raise ValueError('An application MongoDB database is required')
    # Check the exact image, both datastores and all volumes before taking any service offline.
    run(['image', 'inspect', HELPER], stdout=subprocess.DEVNULL)
    running = []
    for name in names:
        state = output(['container', 'inspect', '-f', '{{.State.Running}}', name])
        if name in (args.mysql, args.mongo):
            if state != 'true':
                raise ValueError('Both databases must be running')
        elif state == 'true':
            running.append(name)
    for name, dest in [(args.api, '/data/uploads'), (args.ai, '/data')]:
        mounts = json.loads(output(['container', 'inspect', '-f', '{{json .Mounts}}', name]))
        if not any(m['Destination'] == dest and m['Type'] in ('bind', 'volume') and m['RW'] for m in mounts):
            raise ValueError('Expected a writable data mount at ' + dest)
    return running


def mysql(container, command, **kwargs):
    return run(['exec', '-i', container, 'sh', '-c', 'export MYSQL_PWD="$MYSQL_ROOT_PASSWORD"; ' + command], **kwargs)


def mongo(container, command, *, database=None, **kwargs):
    # Credentials stay in the container; do not print or place them in host arguments.
    shell = 'set --; if [ -n "$MONGO_INITDB_ROOT_USERNAME" ]; then set -- --username "$MONGO_INITDB_ROOT_USERNAME" --password "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin; fi; '
    env = ['-e', 'PBL4_BACKUP_DB=' + database] if database else []
    return run(['exec', '-i', *env, container, 'sh', '-c', shell + command], **kwargs)


def volume(container, path, command, *, write=False, **kwargs):
    mount = container if write else container + ':ro'
    return run(['run', '--rm', '--pull=never', '-i', '--network', 'none', '--volumes-from', mount,
                HELPER, 'sh', '-c', f'cd {path} && {command}'], **kwargs)


def backup(args):
    running = preflight(args)
    directory = args.directory
    directory.mkdir(mode=0o700, parents=True, exist_ok=False)
    started = time.monotonic()
    restart_error = None
    try:
        if running:
            run(['stop', *running], stdout=subprocess.DEVNULL)
        with (directory / FILES[0]).open('wb') as out:
            mysql(args.mysql, 'exec mysqldump --single-transaction --routines --triggers --events --no-tablespaces --set-gtid-purged=OFF -uroot "$MYSQL_DATABASE"', stdout=out)
        with (directory / FILES[1]).open('wb') as out:
            mongo(args.mongo, 'exec mongodump "$@" --db "$PBL4_BACKUP_DB" --archive --gzip', database=args.mongo_db, stdout=out)
        for name, container, path in [(FILES[2], args.api, '/data/uploads'), (FILES[3], args.ai, '/data')]:
            with (directory / name).open('wb') as out:
                volume(container, path, 'tar czf - .', stdout=out)
    finally:
        if running:
            # not start: a stop cut short by SIGTERM still finishes inside the daemon, after which start was a no-op
            try:
                run(['restart', *running], stdout=subprocess.DEVNULL)
            except subprocess.CalledProcessError as error:  # the dumps are still good: publish them, then fail
                restart_error = error
                print('RESTART FAILED, start these containers by hand:', *running, file=sys.stderr)
    # Hash the immutable dumps after restarting. Publish the manifest only when all are complete.
    if any(not (directory / name).stat().st_size for name in FILES):
        raise ValueError('Empty backup file')
    manifest = {'format': 1, 'mongo_db': args.mongo_db, 'created_at_unix': time.time(),
                'files': {name: digest(directory / name) for name in FILES},
                'seconds': round(time.monotonic() - started, 2)}
    temp = directory / 'manifest.tmp'
    temp.write_text(json.dumps(manifest, indent=2) + '\n')
    temp.replace(directory / 'manifest.json')
    verify(directory)
    print('Backup verified:', directory)
    if restart_error:
        raise restart_error


def prune(root):
    """Keep the newest copy of each of the latest 7 days and 4 weeks. Only removes complete YYYYMMDD-HHMM copies."""
    copies = sorted((d for d in root.iterdir() if re.fullmatch(r'\d{8}-\d{4}', d.name)
                     and not d.is_symlink() and (d / 'manifest.json').is_file()), reverse=True)
    days, weeks = {}, {}
    for copy in copies:
        day = datetime.strptime(copy.name[:8], '%Y%m%d')
        days.setdefault(day, copy)
        weeks.setdefault(day.isocalendar()[:2], copy)
    for copy in set(copies) - {*list(days.values())[:7], *list(weeks.values())[:4]}:
        shutil.rmtree(copy)


def daily(args):
    root = args.directory
    args.directory = root / time.strftime('%Y%m%d-%H%M')
    if args.directory.exists():
        raise ValueError('This minute already has a backup')
    try:
        backup(args)
    finally:
        if (args.directory / 'manifest.json').is_file():
            prune(root)
        else:
            shutil.rmtree(args.directory, ignore_errors=True)  # failing every night must not fill the disk


def restore(args):
    verify(args.directory)  # validate ALL files before changing any destination
    if preflight(args, recovery=True):
        raise ValueError('Create recovery API/AI/web containers without starting them')
    count = mysql(args.mysql, 'exec mysql -N -B -uroot "$MYSQL_DATABASE" -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()"', stdout=subprocess.PIPE).stdout.strip()
    if count != b'0':
        raise ValueError('Destination MySQL database must be empty')
    databases = mongo(args.mongo, '''exec mongosh "$@" --quiet --eval 'JSON.stringify(db.adminCommand({listDatabases:1,nameOnly:true}).databases.map(x=>x.name).filter(x=>!["admin","local","config"].includes(x)))' ''', stdout=subprocess.PIPE).stdout.decode().strip()
    if json.loads(databases) != []:
        raise ValueError('Destination MongoDB must have no application databases')
    for container, path in [(args.api, '/data/uploads'), (args.ai, '/data')]:
        if volume(container, path, 'find . -mindepth 1 -maxdepth 1 -print -quit', stdout=subprocess.PIPE).stdout.strip():
            raise ValueError('Destination volume must be empty: ' + container)
    started = time.monotonic()
    with (args.directory / FILES[0]).open('rb') as source:
        mysql(args.mysql, 'exec mysql -uroot "$MYSQL_DATABASE"', stdin=source)
    with (args.directory / FILES[1]).open('rb') as source:
        mongo(args.mongo, '''exec mongorestore "$@" --archive --gzip --stopOnError --nsExclude 'admin.*' --nsExclude 'config.*' --nsExclude 'local.*' ''', stdin=source)
    for name, container, path in [(FILES[2], args.api, '/data/uploads'), (FILES[3], args.ai, '/data')]:
        with (args.directory / name).open('rb') as source:
            volume(container, path, 'tar xzf -', write=True, stdin=source)
    print(f'Restored in {time.monotonic() - started:.2f}s. API/AI/web remain stopped for validation.')


def main():
    check_runtime()
    # Shutdown, logout, cron stop or closed terminal: still run backup()'s finally, which starts API/AI/web again.
    for sig in (signal.SIGTERM, getattr(signal, 'SIGHUP', signal.SIGTERM)):  # Windows has no SIGHUP
        signal.signal(sig, lambda *_: sys.exit(143))
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['backup', 'daily', 'verify', 'restore'])
    parser.add_argument('directory', type=Path, help='daily: parent directory of the YYYYMMDD-HHMM copies')
    for name in ['mysql', 'mongo', 'api', 'ai', 'web']:
        parser.add_argument('--' + name)
    parser.add_argument('--mongo-db', help='Application database name (MONGO_DB in API configuration); required for backup')
    args = parser.parse_args()
    if args.action in ('backup', 'daily') and not args.mongo_db:
        parser.error('--mongo-db is required; administrative databases are not backed up')
    if args.action == 'verify':
        verify(args.directory)
        print('All checksums match')
    else:
        if not all([args.mysql, args.mongo, args.api, args.ai]):
            parser.error('--mysql --mongo --api --ai are required container names')
        # The second of two runs would find API already stopped, leave it alone and dump while the first restarts it.
        lock = open(__file__)
        try:
            if fcntl:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SystemExit('Another backup or restore is running') from None
        globals()[args.action](args)


if __name__ == '__main__':
    main()
