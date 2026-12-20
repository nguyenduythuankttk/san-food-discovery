"""Exercise the real backup CLI helpers on disposable offline databases and anonymous volumes."""
import secrets
import subprocess
import tempfile
import time
from pathlib import Path
from types import SimpleNamespace

import backup_restore as br

MYSQL = 'mysql:8.4@sha256:a81d043930e51745522bd5c430961cf8286f0a23f0a9a2a6e0108f7ea71b0902'
MONGO = 'mongo:7@sha256:32979a1189dfdc44da3f5ed40d910495f5ad8f6f7f77556646f890a30b2d3f56'
# These credentials only exist in --network none fixtures.
MYSQL_CMD = ['mysql', '-uroot', '-pfixture', '-N', '-B', 'fixture', '-e']
MONGO_CMD = ['mongosh', '--quiet', '-u', 'root', '-p', 'fixture', '--authenticationDatabase', 'admin', '--eval']


def wait_ready(container, command):
    for _ in range(90):
        try:
            br.run(['exec', container, *command], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=5)
            return
        except (subprocess.CalledProcessError, subprocess.TimeoutExpired):
            time.sleep(1)
    raise RuntimeError('Fixture database did not start')


def drill():
    br.check_runtime()
    for image in (MYSQL, MONGO, br.HELPER):
        br.run(['image', 'inspect', image], stdout=subprocess.DEVNULL)
    created = []
    key = secrets.token_hex(8)

    def create(prefix, role, *args, start=True):
        name = f'pbl4-{prefix}-{key}-{role}'
        cid = br.output(['create', '--pull=never', '--network=none', '--name', name, *args])
        created.append(cid)
        if start:
            br.run(['start', cid], stdout=subprocess.DEVNULL)
        return name

    def group(prefix, directory):
        src = prefix == 'fixture'
        mysql = create(prefix, 'mysql', '-e', 'MYSQL_ROOT_PASSWORD=fixture', '-e', 'MYSQL_DATABASE=fixture', MYSQL)
        mongo = create(prefix, 'mongo', '-e', 'MONGO_INITDB_ROOT_USERNAME=root',
                       '-e', 'MONGO_INITDB_ROOT_PASSWORD=fixture', MONGO)
        api = create(prefix, 'api', '-v', '/data/uploads', br.HELPER, 'sleep', '600', start=src)
        ai = create(prefix, 'ai', '-v', '/data', br.HELPER, 'sleep', '600', start=src)
        # TCP waits for MySQL's final server, after the entrypoint's socket-only initialization.
        wait_ready(mysql, MYSQL_CMD[:-1] + ['-h127.0.0.1', '-e', 'SELECT 1'])
        wait_ready(mongo, MONGO_CMD + ['if (!db.adminCommand({ping:1}).ok) quit(1)'])
        return SimpleNamespace(mysql=mysql, mongo=mongo, api=api, ai=ai, web=None,
                               directory=directory, mongo_db='fixture')

    try:
        with tempfile.TemporaryDirectory() as root:
            source = group('fixture', Path(root) / 'backup')
            br.output(['exec', source.mysql, *MYSQL_CMD, 'CREATE TABLE sample(id INT); INSERT INTO sample VALUES (42)'])
            br.output(['exec', source.mongo, *MONGO_CMD, 'db.getSiblingDB("fixture").sample.insertOne({value:42})'])
            for c, file in [(source.api, '/data/uploads/fixture'), (source.ai, '/data/fixture')]:
                br.run(['exec', c, 'sh', '-c', 'echo 42 > ' + file])
            br.backup(source)
            br.verify(source.directory)
            for name in (source.api, source.ai):
                if br.output(['inspect', '-f', '{{.State.Running}}', name]) != 'true':
                    raise RuntimeError('Source fixture was not resumed')
            start = time.monotonic()
            target = group('recovery', source.directory)
            br.restore(target)
            results = [
                br.output(['exec', target.mysql, *MYSQL_CMD, 'SELECT id FROM sample']),
                br.output(['exec', target.mongo, *MONGO_CMD, 'db.getSiblingDB("fixture").sample.findOne().value']),
            ]
            for container, path in [(target.api, '/data/uploads'), (target.ai, '/data')]:
                results.append(br.volume(container, path, 'cat fixture', stdout=subprocess.PIPE).stdout.decode().strip())
            if results != ['42'] * 4:
                raise RuntimeError('Restored data does not match fixture')
            print(f'MySQL, Mongo, uploads, AI verified. Fixture recovery including setup: {time.monotonic()-start:.1f}s')
            try:
                br.restore(target)
            except ValueError as exc:
                if 'database must be empty' not in str(exc):
                    raise
            else:
                raise RuntimeError('Non-empty destination was accepted')
    finally:
        # Only remove IDs returned by this invocation, including their anonymous volumes.
        if created:
            br.run(['rm', '-f', '-v', *created], stdout=subprocess.DEVNULL)


if __name__ == '__main__':
    drill()
