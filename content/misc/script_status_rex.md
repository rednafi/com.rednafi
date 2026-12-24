---
title: "Showing script status in Rex"
slug: script-status-rex
date: 2026-12-23
description: >-
    Run long-running scripts in their own Rex tab and see their progress on the tab's icon.
tags:
    - Python
    - Shell
    - Unix
aliases: []
discussions: []
mermaid: false
type_label: ""
atprotoPath: /misc/script-status-rex/
atUri: "at://did:plc:fgtm2c26vfcj74rfmeggbyqj/site.standard.document/3n5essbeb5v26"
---

Since October, I've been using [Rex] as my primary terminal emulator. When I have a
long-running script that I need to tail, I add a `--rex` flag to it. The flag makes the
script run in its own tab and show its progress on the tab's icon. I don't remember where I
learned this trick, but I've found it very useful.

For example, I have a script called `linkrot.py` that finds dead links on this blog:

- It reads the Markdown files in the `content` directory.
- It makes a request to every link in them.
- It prints the links that are dead.

It takes roughly three minutes, so I like to tail it in a separate tab in Rex:

```sh
uv run linkrot.py content --rex
```

![linkrot opens in its own tab, and the tab's icon fills up while I use the shell][image_1]

The script runs in a background tab named `linkrot` while I stay in my shell. The icon of
that tab is a small pie that fills up as the links get checked. I can open the tab whenever
I want to see the output, and I can even close Rex's window without stopping the script. I
think this is worth doing for any script that runs long enough to make you wonder if it's
still working.

## Reporting progress

Rex can't tell how far along a script is unless the script reports it. The script does that
with an escape sequence called [OSC 7501], which was designed by the Rex team. The script
writes a few bytes to the terminal to say what it's doing, and the terminal decides how to
show that. You can try it without a script by pasting this into a new Rex tab:

```sh
printf '\e]7501;state=working:progress=41\a'; sleep 5
```

![The tab's icon turns into a pie that's 41% full while the command runs][image_2]

You won't see any output in the terminal, because the sequence only turns the tab's icon
into a pie that's 41% full. Here's what each part of it means:

- `\e]7501;` starts the sequence and `\a` ends it. The number tells the terminal that this
  is a status report.
- `state` says what the program is doing, and it's the only field that's required. It can be
  `idle`, `working`, `blocked`, `done`, or `error`.
- `progress` is a percentage from 0 to 100, which is what the pie shows.

Rex can clear the `working` state as soon as your prompt is back, so the `sleep` keeps the
command running long enough for you to see the icon.

When `linkrot.py` runs in its own tab, it prints the same kind of sequence after every
request. It also sends its name in the `app` field and a short message in the `msg` field:

```py
def report_status(state: str, message: str, progress: int | None) -> None:
    text = b64encode(message.encode()).decode()
    fields = f"state={state}:app=linkrot:msg={text}"
    if progress is not None:
        fields += f":progress={progress}"
    print(f"\033]7501;{fields}\a", end="", file=sys.stderr, flush=True)
```

The `\033` here is the same escape character as the `\e` in the shell command. Python
doesn't support `\e`, so I use `\033` instead. The message is encoded in base64 because the
OSC 7501 spec requires it.

The state that the script reports depends on how the run is going:

- `working` after each request, together with the current percentage.
- `done` once it has checked every link.
- `error` if it raises an exception, with the text of the exception as the message.
- `idle` if I stop it with Ctrl+C.

It's easy to miss a script that crashes in a background tab. Rex's sidebar has an Activity
view that helps with this. It groups programs by their state, and the ones that report
`error` go under Failed with the exception below their name.

In the run below, one of the Markdown files isn't valid UTF-8, so the script can't read it
and crashes. I can see the reason in the sidebar, and the full traceback is still in the
tab:

![The script fails, and Rex shows the exception in the sidebar][image_3]

## Opening the tab

I still want the script to work outside Rex, so the code that checks the links doesn't know
about `--rex`. The flag is handled in `main`:

```py
if args.rex and in_rex():
    open_rex_tab(args.root)
    return
```

The `in_rex` function checks that the script is running inside Rex and that `rex`, the
command-line tool that controls it, is available. If either check fails, the flag has no
effect and the script runs in the current shell. Otherwise, the script starts a second copy
of itself in a new tab, with the same directory that I passed on the command line:

```py
def open_rex_tab(root: Path) -> None:
    rex = ["rex", "window", "new", "linkrot", "--focus=false", "--keep-open"]
    script = [sys.executable, __file__, str(root), "--status"]
    subprocess.run([*rex, "--cwd", os.getcwd(), "--", *script], check=True)
```

Here's what each part of the command does:

- `rex window new linkrot` opens a new tab named `linkrot`. The `rex` command calls a tab a
  window.
- `--focus=false` keeps me in the tab that I'm already in.
- `--keep-open` leaves the output on the screen after the script exits.
- `--status` goes to the second copy of the script and makes it print the escape sequence.

## Detaching and reattaching

Rex is split into a [server][rex server] that runs the programs and an app that displays
them. The Mac app starts a server in the background for you. Since the script runs on the
server, I can close Rex's window to detach from it and open the window again to reattach:

![I close Rex's window, and the script is further along when I reopen it][image_4]

To check that the script doesn't need the app at all, I started a second Rex server and ran
it there on a directory with 40 test links. It had checked 5 links when I detached and 21
when I reattached eight seconds later. If I close the tab, the script stops too, unless I
bring the tab back quickly with [Undo Close].

I think running scripts this way is most useful on a remote machine that has its own Rex
server. I can connect to it [over SSH], start the script there, and close my laptop. On
Linux, the server [stops when you log out]. To keep it running, run `loginctl enable-linger`
on that machine once.

The full script is [in this gist]. I re-created the clips from real runs, so Rex may look
slightly different on your machine.

> [!NOTE]
>
> In the olden days, I would have probably generalized this and turned it into a tiny
> library that my script's entry point could invoke. Nowadays, the juice probably isn't
> worth the squeeze anymore, because I can point an agent at the gist and ask it to do the
> same thing in another script.

<!-- references -->
<!-- prettier-ignore-start -->

[rex]:
    https://www.superlogical.com/rex

[osc 7501]:
    https://www.superlogical.com/rex/docs/build/program-status

[rex server]:
    https://www.superlogical.com/rex/docs/what-is-rex

[undo close]:
    https://www.superlogical.com/rex/docs/reference/mac-actions#action-session-undo-close

[over ssh]:
    https://www.superlogical.com/rex/docs/linux/remote-access#ssh

[stops when you log out]:
    https://www.superlogical.com/rex/docs/linux/remote-access#ssh

[in this gist]:
    https://gist.github.com/rednafi/b45ceeac233bb5bb8d6b55084576b30e

<!-- linkrot opens in its own tab, and the tab's icon fills up while i use the shell -->
[image_1]:
    https://blob.rednafi.com/misc/script-status-rex/open-tab-827a112d582c.webp

<!-- the tab's icon turns into a pie that's 41% full while the command runs -->
[image_2]:
    https://blob.rednafi.com/misc/script-status-rex/paste-command-2e964c806039.webp

<!-- the script fails, and rex shows the exception in the sidebar -->
[image_3]:
    https://blob.rednafi.com/misc/script-status-rex/show-failure-a7517c9d193c.webp

<!-- i close the rex window, and the script is further along when i reopen it -->
[image_4]:
    https://blob.rednafi.com/misc/script-status-rex/close-window-3d48cb6f2a16.webp

<!-- prettier-ignore-end -->
