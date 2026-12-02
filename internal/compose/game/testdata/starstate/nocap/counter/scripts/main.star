# Plugin state fixture (38.4): the counter after it dropped its state (no
# state capability, no STATE_VERSION); a saved count is dropped on load.

def on_hour(ctx):
    ctx.message("counter without state")
