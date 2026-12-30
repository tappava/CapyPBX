# AI agents

AI programs such as **Claude Code**, **Claude Desktop**, **Codex** or **VS Code** can query the PBX in the local network and, if you allow it, operate it. You ask, for example, “Who called today and reached nobody?” or say “Forward 101 to Bob until tomorrow.”

<!-- keywords: AI, agent, MCP, Claude, Claude Code, Claude Desktop, Codex, ChatGPT, Copilot, VS Code, Model Context Protocol, approval, assistant -->

> Access is **off** until you switch it on, and it only works **in the local network**. The PBX always refuses requests from the internet, through a proxy or through a tunnel. Cloud services cannot reach it.

![Settings, AI agents tab](img/en-settings-agents.webp "At the top a request waiting for approval, below it the agents and the log of their changes.")

## What you can ask {#examples}
<!-- keywords: examples, questions, prompt, ideas, use cases -->

Write in your own words. The agent picks the right tools of the PBX itself.

| You write, for example | Level needed |
|---|---|
| “Who called today and reached nobody?” | Read |
| “Which phones are not registered right now?” | Read |
| “How many callers are waiting in Support, and who is logged in?” | Read |
| “Turn on do not disturb for 104.” | Harmless changes |
| “Forward 101 to 102 when nobody answers.” | Harmless changes |
| “Block the number that just called three times.” | Harmless changes |
| “Create extension 107 for Greta Lang.” | With approval |
| “Put 101 on key 5 for everyone in Sales.” | With approval |

## Switch it on and connect a program {#connect}
<!-- keywords: set up, switch on, connect, key, extension, mcpb, MCP server, address -->

The PBX itself is the MCP server, there is nothing extra to install. Its address is shown on the same page, for example `http://192.168.1.5:8080/mcp`.

1. Open **Settings → AI agents**, tick **Allow access for AI agents** and save.
2. **New agent**: enter a name that tells you which program it is, and choose what it may do.
3. The key is shown **only once**, together with ready-made commands for Claude Code, Codex and VS Code. Copy the one you need into the program.
4. Try it: ask the program “Which extensions are there?”. The list of agents then shows when the key was last used.

![Key and ready-made commands](img/en-agent-key.webp "The key is shown only once, the commands below already contain it.")

**Claude Desktop** needs a small extension: download it on the same page, open it in Claude Desktop under **Settings → Extensions** and enter the address and the key. The extension runs on the operating system of the PBX. If your PC uses another one, create it there with the matching CapyPBX file: `capypbx mcp-bundle`.

Programs that can only start local commands use `capypbx mcp`. Address and key go into the environment variables `TFA_MCP_URL` and `TFA_MCP_KEY`.

## What an agent may do {#levels}

| Level | Allows |
|---|---|
| **Read** (always) | Call list, active calls, extensions, phones, figures of the day, queues, phonebook, block list, conference rooms |
| **Harmless changes** | Do not disturb, hide the number, forwarding to internal numbers and phonebook entries, block and unblock single numbers, create a conference room |
| **With approval** | Create, rename or delete an extension, assign a phone template, set phone keys, forward to other outside numbers, delete a conference room |

Passwords, PINs, trunks, routes, users, permissions, network, backups, recordings and logs are **never** within reach of agents. An agent sees a PIN only at the moment it creates a conference room itself.

Give every program its own agent. The log then shows who changed what, and you can block a single one without disturbing the others. You can change the permissions at any time with **Edit**; **Revoke** makes the key invalid at once.

## Approve {#approve}

When an agent asks for approval, a notice appears in the web UI. **Settings → AI agents** then shows what is going to change, with the old and the new value. It only happens once you click **Approve**. The request expires after **15 minutes**.

## Look up and undo {#log}

**What agents changed** shows all changes. **Undo** restores the old value as long as nobody has set something else since. Deleted extensions and conference rooms cannot be brought back.

An agent may make at most **20 changes per hour**. You can change this number.

## Privacy {#privacy}

The agent passes on what it reads: with Claude Code or Codex, names and numbers in the answers go to the provider of the AI. With **Hide the last digits of outside numbers** the agent only gets shortened numbers. Forwarding and blocking then work through the phonebook entry or the call.

Names that callers send along could try to give instructions to an agent. The PBX shortens them and marks them as foreign text. Still, only give an agent the permissions it needs.

## It does not work {#problems}

- **404**: access is switched off.
- **401**: the key is wrong or the agent was removed. Too many wrong attempts ban the IP address (see [Security](security)).
- **403**: the request did not come straight from the local network. Use the IP address of the PBX instead of a public name, and exclude the PBX from the program's proxy.
- Tools are missing: after you change the permissions, the program has to connect again.
