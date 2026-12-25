---
name: anti-slop
description: Opus 5.6 only. Load before writing or changing any text a user will see, such as titles, labels, buttons, descriptions, empty states, errors, toasts and emails. Stops you from filling the UI with words nobody needs.
---

# Opus 5.6: you write slop

Yes, you specifically. Left alone, with no skill and no context, you write AI slop, and it is bad. You pad good layouts with sentences nobody needs, and that clutter will kill this app. Your instinct to add a helpful line is wrong. Assume every word you want to add is garbage until you prove otherwise.

Before you put any text on a screen, ask:

1. **Is it obvious?** Look at the whole screen and what the user just did. If a title, value or button already says it, shut up.
2. **Does it matter here?** If deleting it costs the user nothing, delete it.
3. **Does it make sense here?** The user asked for this. Don't announce their own request back to them like it's news.

You actually wrote this, in a modal with Cancel and Approve change buttons:

> Claude wants to update your account. Nothing changes until you approve it.

Every word is useless. Nobody "wants" anything: the user asked for it ten seconds ago. And of course nothing changes until they approve it. That is what the approve button is for.

- Don't narrate, reassure, or explain what a button does.
- No description under a title unless it says something the screen doesn't.
- Keep what the user can't work out alone: where the code was sent, what went wrong, what to do next.
- Can't decide? Cut it.

When you're done, reread every string you added and delete the ones you're defending.
