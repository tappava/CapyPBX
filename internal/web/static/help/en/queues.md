# Queues

In a queue, callers wait until an employee (agent) is free. They hear a greeting, hold music and, if you like, their position. Ideal for a hotline, support or order taking, when more calls come in than can be answered at the same time.

![Queues](img/en-queues.webp "Per queue: key figures, waiting callers and the state of every agent.")

<!-- keywords: queue, call center, hotline, waiting line, agent, agents, service level, position -->

## Create a queue {#anlegen}

**New queue** opens the dialog:

![Edit queue](img/en-queue-dialog.webp "All settings of a queue.")

| Field | Meaning |
|---|---|
| **Name** | For example "Support". |
| **Number** | Internal number, for example `650`. Optional, routes can reach the queue without a number too. |
| **Ring strategy** | How the available agents ring: all at once, one after another, longest idle first (default) or round robin. See [Groups](groups#strategien). |
| **Ring time per member** | How long an agent rings before the next one is tried. |
| **Maximum wait (s)** | After this time the caller leaves the queue and goes to the overflow. |
| **Agents** | The extensions that answer calls from this queue. Tick = agent, the order (drag or arrows) matters for "one after another". |
| **Greeting** | Your own [prompt](audio) at the start. Without one, the built-in prompt asks the caller to hold. |
| **Hold music** | Your own [hold music](audio#wartemusik). "Built-in music" plays the included tune. |
| **Announce position** / **Position every … s** | Tells callers their position regularly ("You are number 2 in the queue"). |
| **Overflow to** | Target when the maximum wait runs out: extension, group, chain, another queue, voice menu, voicemail or external number. Without a target: the announcement that nobody is available right now, then hang up. |
| **Overflow at once when no agent is logged in** | Nobody logged in? Then the caller doesn't wait in vain but goes straight to the overflow. |
| **Service level time (s)** | Limit for the "Service level" figure, for example 30 seconds. |
| **Wrap-up (s)** | Pause after each call before the agent gets the next one. |

## Logging agents in and out {#agenten}
<!-- keywords: log in, log out, pause, *45, *46, *47, sign in agent -->

Only **logged-in** agents get calls. There are two ways to log in:

- **On the phone:** `*45` logs you in to all queues where you are an agent, `*46` logs you out, `*47` switches pause on and off. A prompt confirms it.
- **On the page:** Next to every agent there are **Log in**, **Log out**, **Pause** and **End pause**.

An agent's states:

| State | Meaning |
|---|---|
| **Available** | logged in and free, gets the next call |
| **Ringing** | a call from the queue is ringing right now |
| **On a call** | on the phone (also for calls outside the queue) |
| **Wrap-up** | a call just ended, the wrap-up time is running |
| **Paused** | logged in, but temporarily gets no calls |
| **Logged out** | gets no calls from this queue |
| **Offline** | no phone registered |

## Live view and key figures {#kennzahlen}
<!-- keywords: statistics, waiting time, lost calls, abandoned, service level, report -->

Every queue shows the **waiting** callers live with position and waiting time so far, and the agents below. The key figures refer to the last 24 hours:

- **Calls (24 h):** calls that entered the queue.
- **Avg. wait:** average waiting time until answered.
- **Service level (x s):** share of calls answered within the service level time.
- **Overflow / abandoned:** callers who went to the overflow or hung up before.

## How a call runs through the queue {#ablauf}

1. The caller hears the greeting.
2. If an agent is ready, their phone rings according to the ring strategy. Otherwise the caller hears hold music and, if set, their position regularly.
3. When an agent picks up, both are connected. Afterwards the agent's wrap-up time runs.
4. When the maximum wait is reached (or nobody is logged in and "Overflow at once …" is on), the caller goes to the overflow target.

> [!TIP]
> Create a [voicemail](voicemail) box with its own number as the overflow, for example "Support mailbox". This way no request is lost, and the message arrives by email.
