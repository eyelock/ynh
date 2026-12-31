<!-- Explanation. Checked against docs/vendor-tiers.md, docs/vendor-parity.md and a build of develop at b3c1afc8, 2026-12-31. -->

# What a Vendor's Support Tier Means for You

One harness runs on five vendors, but ynh does not promise the same thing about all five. Each vendor
has a **support tier**, core or extended. The tier tells you how much of what you read in ynh's docs
has to be proven on your vendor before a release ships.

| Vendor | Tier | What you can expect |
|---|---|---|
| Claude Code, Codex, Copilot CLI, OpenCode | core | What a release claims is to be shown working on your vendor before the release ships. A gap in it holds the release back. |
| Cursor, and any harness ynh adds later | extended | Best effort. A feature can ship before anyone has seen it work on your vendor. |

[Vendor Support Tiers](vendor-tiers.md) is the definition, with the exact release rule. This page is
about what follows from it.

## Why there are two tiers

ynh cannot test a vendor whose CLI it cannot run. In November 2026, Cursor's folder trust and licence
blocked the live checks for v0.18.0. The release named Cursor beside the other four, so it stalled for
everyone until a decision
[waived Cursor](https://github.com/eyelock/ynh/issues/729#issuecomment-6875830532).

The tiers were decided the day after that waiver, so that a vendor ynh cannot check never holds a release
back again ([ynh #881](https://github.com/eyelock/ynh/issues/881)). The vendor stays, and the docs say what has
not been shown on it.

## What core means for you

On a core vendor, a feature that a release claims should work, and if it does not, that is a bug to
[report](https://github.com/eyelock/ynh/issues).

Core does not mean that the four vendors are the same. Codex can deny only its shell tool, for example,
and OpenCode has no effort setting. No release of ynh can add what a vendor does not have. Core also
does not mean that every feature is proven today: [Vendor Feature Parity](vendor-parity.md) marks the
ones that are not, on core vendors too.

## What extended means for you

Extended does not mean broken, and it does not mean unsupported. ynh has an adapter for Cursor,
`ynh vendors` lists it, and the same harness assembles for it. The difference is in the evidence. For
some features nobody has yet watched Cursor do the thing through ynh, and a release ships anyway.

So on an extended vendor "it shipped" and "it was seen working" are two separate facts. The parity page
keeps them apart: **U** there means unverified, so nobody can yet say that it works or that it does not.
Release notes can say it too, as v0.20.0's do for
[a person's own Cursor run](release-notes/v0.20.0.md#a-person-s-own-cursor-run-carries-the-harness).

This matters most where a harness protects you. A guard that you rely on, such as a hook that blocks a
tool, deserves a look at its own row on the parity page first. Under `ynh agent run` on Cursor, for
instance, a harness's hooks [do not run](vendor-parity.md#l36-the-cursor-backend-not-shown-live).

## The tier is a promise, not a setting

Nothing in ynh reads the tier. It does not change how a session starts, and `ynh vendors` does not
print it. A harness author does not need a second harness for an extended vendor. The tier only says
how ynh's maintainers treat a gap: on a core vendor it can stop a release, and on an extended one it
never does.

That also makes the tier a poor way to choose a vendor by itself. If the features your harness needs
are marked **Y** (works) for Cursor, its tier takes nothing away from them. If the one you need is **X**
(the vendor cannot do it) on a core vendor, the tier does not help you.

## How a vendor moves up

A new vendor always starts as extended, open source or not. OpenCode is open source and core, so the
licence of the CLI is not what decides. Two things have to be true before a vendor can become core:
nothing in its column on the parity page is still unverified, and ynh can run its CLI, with a working
account, each time a release is checked. Cursor lacked the second for v0.18.0. Even then a vendor moves
only by a
[recorded decision](vendor-tiers.md#how-a-vendor-moves-between-tiers).

A core vendor can move down too, when its live checks can no longer be run. A bug is not a reason to
move it, because then a release could escape a gap by changing the label.

For you, a live run on an extended vendor is useful evidence. If you see a feature that is marked
**U** work, or fail, an [issue](https://github.com/eyelock/ynh/issues) with the vendor's version and
what you ran tells the maintainers something they could not check.

## Related

- [Vendor Support Tiers](vendor-tiers.md): the definition, the release rule and the criteria.
- [Vendor Feature Parity](vendor-parity.md): what works on each vendor, feature by feature.
- [Vendor Support](vendors.md): how each vendor is launched and where its files go.
