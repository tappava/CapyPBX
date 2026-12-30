# Groups

A group combines several extensions, for example "Sales" or "Reception". A call to the group rings the members, at the same time or one after another depending on the ring strategy. A person can be in any number of groups.

![Groups and chains](img/en-groups.webp "The Groups & chains page: call chains at the top, groups below, feature codes on the right.")

<!-- keywords: ring group, hunt group, team, department, call group -->

## Create a group {#anlegen}

1. Open **Groups & chains** and click **New group**.
2. Enter a **Name**, for example "Sales".
3. Optionally a **Number**, for example `600`. Then the group can be called directly from inside. Without a number you reach it through inbound routes, chains or voice menus.
4. Choose the **Ring strategy** and the **Ring time per member**.
5. Tick the **Members** and put them in the order you want by dragging or with the arrows.
6. **Save.**

![Edit group](img/en-group-dialog.webp "Tick and sort the members. The order matters for “one after another”.")

## Ring strategies {#strategien}
<!-- keywords: simultaneous, sequential, one after another, round robin, longest idle, linear, parallel -->

| Strategy | How it rings |
|---|---|
| **all at once** | All available members ring at the same time. Whoever picks up first gets the call, the others stop ringing. |
| **one after another** | In the order you set, each member for the ring time, then the next. |
| **longest idle first** | Whoever hasn't been on the phone the longest rings first, then the next. Spreads the work fairly. |
| **round robin** | Like one after another, but each call starts at the next member. |

The **Ring time per member** (in seconds) applies to all strategies except "all at once". With "all at once" the group rings for up to 60 seconds.

Members who are on a call, have "Do not disturb" on or are offline are skipped. If nobody is available, the group counts as busy. In a [call chain](chains) the next step then takes over.

## What happens if nobody picks up? {#niemand}

If a group rings on its own, the call ends unanswered when the time runs out. So that no call is lost, there are three ways:

- Put the group into a [call chain](chains), for example with voicemail as the last step.
- Attach a [time rule](timectl) to the group that redirects outside opening hours.
- Use a [queue](queues) instead of a group, where callers wait.

## Picking up calls {#heranholen}
<!-- keywords: pickup, call pickup, take over, answer for colleague, *8, ** -->

When a colleague's phone rings, you can answer the call on your phone:

| Code | Effect |
|---|---|
| `*8` | Picks up a call that is ringing at a member of **your own groups**. |
| `**101` | Picks up the call that is ringing at **extension 101** (directed pickup). |

It's even easier with a [status key](linekeys): when it flashes, one press answers the call.

## Call parking {#parken}
<!-- keywords: park, parking slot, call park, 70, 71, take over -->

On the right of the page, the **Call parking** card shows all slots and who is waiting there right now. A call that someone transfers to the park number waits with music on the first free slot. Any phone takes it by dialing the slot. How to use it on the phone is described in [On the phone](phone-usage#parken).

**Edit** (administrators only):

| Field | Meaning |
|---|---|
| **Turn on call parking** | Switches the function on or off. |
| **Park number** | Transfer here to park on the first free slot. Default `70`. |
| **First slot** and **number of slots** | Default `71` to `79`. The numbers must not belong to an extension or group. |
| **Ring back after (s)** | If nobody takes the call, it rings back at the person who parked it after this time. |
| **If the person who parked it does not answer** | Then the call goes to this target, for example the reception. Empty = hang up. |

With a [park key](linekeys#typen) per slot colleagues see where a call is waiting.

## Transfer {#vermitteln}

Transferring works with the phone's transfer key, blind or attended. How to use it on the phone is described in [On the phone](phone-usage#vermitteln).

## Delete a group {#loeschen}

**Delete** in the dialog removes the group. If it is still used by a route, chain, queue or voice menu, the PBX names it and deletes nothing.
