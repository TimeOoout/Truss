"""CR ledger workflow tools.

The ledger file ``.codereview/ledger.json`` stays the single source of truth;
``cr_ledger.py`` contains the deterministic rendering and validation logic.
"""

import contextlib
import io

from truss_sdk import Plugin, Tool, serve

import cr_ledger


def _run(argv):
    out = io.StringIO()
    err = io.StringIO()
    try:
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = cr_ledger.main(argv)
    except SystemExit as exc:
        code = exc.code if isinstance(exc.code, int) else 1
        if exc.code and not err.getvalue():
            err.write(str(exc.code))
    except Exception as exc:  # make plugin failures visible to the workflow
        raise RuntimeError("cr_ledger.py %s failed: %s" % (" ".join(argv), exc)) from exc
    stdout = out.getvalue()[-16000:]
    stderr = err.getvalue()[-16000:]
    if code != 0:
        detail = (stderr or stdout or "exit %s" % code).strip()
        raise RuntimeError("cr-ledger %s failed: %s" % (" ".join(argv), detail[:3000]))
    return {"ok": True, "exitCode": 0, "stdout": stdout, "stderr": stderr}


def render(_data):
    return _run(["render"])


def check(_data):
    return _run(["check"])


def show(data):
    cr_id = str((data or {}).get("id") or (data or {}).get("cr") or "").strip()
    if not cr_id:
        raise RuntimeError('show requires an input object like {"id": "CR-220"}')
    return _run(["show", cr_id])


serve(Plugin(name="cr-ledger", tools=[
    Tool("render", render),
    Tool("check", check),
    Tool("show", show),
]))
