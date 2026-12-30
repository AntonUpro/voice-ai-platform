"""Exercise SIGTERM on five admitted, silent AudioSocket connections."""
import pathlib
import subprocess
import time
import uuid

root = pathlib.Path(__file__).resolve().parent


def compose(*args):
    return subprocess.check_output(
        [str(root / "compose.sh"), *args], text=True, timeout=25
    ).strip()


def sql(query):
    return compose("exec", "-T", "db", "psql", "-U", "voice_app", "-d", "postgres",
                   "-Atq", "-v", "ON_ERROR_STOP=1", "-1",
                   "-c", "SET LOCAL app.organization_id = '11111111-1111-4111-8111-111111111111'",
                   "-c", query)


def main():
    batch = uuid.uuid4()
    ids = sql(f"""
        INSERT INTO voice_calls (organization_id,call_id,scenario_version,admission,expires_at)
        SELECT '11111111-1111-4111-8111-111111111111','{batch}-'||n,'order-v1',gen_random_uuid(),now()+interval '2 minutes'
        FROM generate_series(1,5) n RETURNING admission
    """)
    command = [str(root / "compose.sh"), "exec", "-T", "caller", "python",
               "-u", "/pilot/probe.py"]
    with subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          text=True) as clients:
        clients.stdin.write(ids)
        clients.stdin.close()
        if clients.stdout.readline().strip() != "active":
            raise RuntimeError("expected five active calls")
        start = time.monotonic()
        compose("kill", "-s", "SIGTERM", "gateway")
        if clients.wait(timeout=20) != 0:
            raise RuntimeError("shutdown probe failed")
        print(f"Media closed after {time.monotonic()-start:.2f} seconds")
    exited = compose("ps", "-aq", "gateway")
    status = subprocess.check_output(["docker", "wait", exited], text=True, timeout=8)
    if status.strip() != "0":
        raise RuntimeError("gateway exit status " + status)
    saved = sql(f"""
        SELECT count(*) FROM voice_calls WHERE call_id LIKE '{batch}-%'
        AND finished_at IS NOT NULL AND reason='canceled'
    """)
    if saved != "5":
        raise RuntimeError(f"saved {saved} cancellations")
    print("All five cancellations persisted")


if __name__ == "__main__":
    main()
