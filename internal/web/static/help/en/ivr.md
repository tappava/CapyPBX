# Voice menus

A voice menu (IVR) greets callers with a prompt and routes them by key press: "For sales, press 1, for support, press 2 …". Menus can be nested, and callers can dial an extension directly if you allow it.

![Voice menus](img/en-ivr.webp "On the left the menus with their key assignment, on the right the test call simulator.")

<!-- keywords: IVR, menu, auto attendant, key selection, phone menu, voice dialog, press 1, direct dial -->

## Create a menu {#anlegen}

1. First create the prompt the menu plays under [Prompts & music](audio). For example "Main menu greeting": "Welcome to Example Ltd. For sales, press 1 …"
2. Open **Voice menus → New voice menu**.
3. Fill in the fields and assign the keys.
4. **Save** and test with the [simulator](#simulator).
5. So that callers from outside reach the menu, point an [inbound route](routing#eingehend) to the voice menu.

![Edit voice menu](img/en-ivr-dialog.webp "Prompt, timing and the assignment of every key.")

## The fields {#felder}

| Field | Meaning |
|---|---|
| **Name** | For example "Main menu". |
| **Number** | Optional, to call the menu internally (handy for testing). |
| **Menu prompt** | The prompt with the choices. |
| **Prompt for invalid input** | Your own prompt for wrong keys. Empty = the built-in "This input is invalid." |
| **Language** | Language of the menu: "Caller's language" (for calls from outside the PBX's default language) or fixed German or English. Your own prompts play in this language if they exist in it. |
| **Wait for input (s)** | How long to wait for a key after the prompt. |
| **Retries** | How often the menu is repeated after no input or a wrong key. |
| **Without input go to** | Target if nothing was pressed after all retries, for example reception. Without a target the PBX hangs up. |
| **Callers may dial an internal number directly** | Direct dial: whoever knows an extension's number can type it during the prompt. |

## Assign keys {#tasten}
<!-- keywords: key 1, key 9, star, hash, pound, submenu, back, repeat, change language -->

With **Add key** you assign the keys 0 to 9, `*` and `#`. Each key only once. Possible actions:

| Action | Effect |
|---|---|
| Extension, group, chain, queue, voicemail | connects to the chosen target |
| Voice menu | opens a **submenu** |
| External number | forwards outside, for example to an emergency service |
| **Language** | switches the language (German/English) and plays the menu again |
| **Repeat menu** | plays the prompt again |
| **Back to the previous menu** | goes back one level from a submenu |
| **Hang up** | ends the call |

> [!TIP]
> A proven layout: `9` for "Deutsch bitte" or "English please", `*` to repeat and `0` for reception. Only mention keys in the prompt that are really assigned.

## Test call simulator {#simulator}
<!-- keywords: test, simulation, try out, test call -->

On the right of the page you can run through a menu without a phone:

1. Choose the **Menu** and the **Language**.
2. Under **Inputs**, enter the keys a caller presses one after another, separated by commas. An empty entry means "pressed nothing". Example: `7, 2` means "first 7, then 2", `, , ` means three times nothing.
3. **Run test call.**

The PBX shows step by step what happens: which menu, which prompt, which input, whether it was invalid, and where the call ends up.

## How a call runs through the menu {#ablauf}

1. The menu prompt plays. The caller may press keys during the prompt.
2. Valid key: the action is carried out.
3. Invalid key: the "invalid" notice, then the menu again.
4. No key within the wait time: "We did not receive any input", then the menu again.
5. After all retries the call goes to the "Without input go to" target or ends.
