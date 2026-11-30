# Plugin state fixture (38.4), version 2: the state is {"count": n};
# migrate wraps a version 1 int count into it.

STATE_VERSION = 2

def migrate(version, state):
    if version == 1:
        return {"count": state}
    return None

def on_hour(ctx):
    s = ctx.state or {"count": 0}
    n = s["count"] + 1
    ctx.set_state({"count": n})
    if n % 3 == 1:
        ctx.message("counter %d" % n)
