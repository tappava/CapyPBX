# Phones (automatic setup)

The PBX sets up Yealink phones by itself (provisioning). You only assign an extension to a phone. Account, password, codecs, keys, phonebook, language, time, message key and firmware come automatically. You can add your own settings for all phones, per model, per template or per device.

![The Phones page](img/en-phones.webp "All phones with model, MAC address, extension and template. On the right the address for automatic setup.")

<!-- keywords: provisioning, auto provisioning, Yealink, T46U, T54W, T33G, T31P, set up, configuration, MAC, DHCP option 66, plug and play, PnP -->

## How a phone finds the PBX {#finden}

Choose one of three ways:

1. **Plug and play (same network):** A phone with factory settings asks the network for a PBX when it starts (SIP multicast to 224.0.1.75) and gets the answer automatically. You don't have to do anything. Can be turned off under **Settings** on this page.
2. **DHCP option 66:** Enter the **Provisioning address** from the right of the page as option 66 in the router. Then every new phone on the network sets itself up, even in other network segments.
3. **By hand:** In the phone's web interface under *Settings → Auto Provision → Server URL*, enter the address, then "Autoprovision Now".

The address has the form `http://<pbx>:8080/prov/<secret-part>/`. **Copy** puts it on the clipboard.

> [!TIP]
> Reset a phone to factory settings: on most Yealink models hold the OK key for about 10 seconds, or use the menu *Advanced → Reset*.

## Assign a phone {#zuweisen}

A phone that has checked in is listed as **Not assigned**.

1. Click **Edit**.
2. Choose the **Extension**, optionally a **Template** and a **Label** (for example "Reception").
3. **Save.** Within two minutes at the latest the phone fetches its configuration and registers.

![Edit phone](img/en-phone-dialog.webp "Extension, template and label of a phone.")

**Add phone** creates a phone in advance, before it is on the network for the first time: with its **MAC address** (on the sticker under the phone, 12 characters) and **Model**.

## The list {#liste}

| Column | Meaning |
|---|---|
| **Phone** | Model, label, MAC address and firmware version. |
| **Extension** | The assigned extension or **Not assigned**. |
| **Template** | The assigned [template](#vorlagen). |
| **Last seen** | When the phone last fetched its **configuration** and when it last **registered**. |

The buttons per phone:

- **Configuration:** your own settings for this phone only, see [Custom settings](#editor).
- **Edit:** change extension, template, label or remove the phone. A removed phone gets no credentials on its next download.
- **⟳ Reload configuration:** The phone fetches the current configuration at once (via SIP "check-sync"). Only for registered phones.
- **⏻ Restart:** Restarts the phone. Ongoing calls are dropped.

## What is set up automatically {#automatisch}

- SIP account with number, name and password, server, port and transport
- codecs in the extension's order
- [line keys](linekeys) with status keys, speed dials and the own line
- message key and lamp for [voicemail](voicemail) (`*97`)
- the PBX's [phonebook](phonebook) under *Directory → CapyPBX*
- language of the phone menu (from the extension's language), time zone, time server
- pickup codes for status keys
- a random admin password for the phone's web interface
- firmware, if you uploaded one

The PBX sends changes to extensions, keys or templates to the phones right away.

## Custom settings and templates {#editor}
<!-- keywords: configuration editor, template, cfg, Yealink parameters, key value, wallpaper, ringtone, phone language -->

For everything the PBX doesn't set on its own, there are custom settings in Yealink format, one per line:

```
# comment
lang.gui = English
phone_setting.backlight_time = 60
features.dnd.enable = 1
```

There are five layers. Later ones override earlier ones:

1. **All models** (table *Models and firmware*, row "All models")
2. **Model**, for example all T46U
3. **Template of the extension**, it follows the person to every phone
4. **Template of the phone**, for example "Reception phones" for one particular device
5. **the individual phone** (**Configuration** button in the phone list)

![More settings of a template with preview](img/en-phone-config.webp "On the left your own lines, on the right, live, the finished file the phone loads. Your lines are highlighted.")

On the right the editor shows a **Preview of the file** exactly as the selected phone downloads it, with all layers combined. Your lines are highlighted in colour. This way you see at once whether a later layer overrides your setting.

### Templates {#vorlagen}
<!-- keywords: template, key layout template, key layout, assign template to extension, new phone, replace phone -->

A template is a named set of **keys** and **custom settings** that you assign to any number of extensions and phones, for example "Reception phones" with status keys for all colleagues, a voicemail key and large fonts.

**New template** opens the editor with name, description and two tabs:

- **Keys:** The phone's keys as a picture, the way they sit next to the display. Under **Keys as on** you choose the model the keys are drawn for (for example T46U with 27 keys on three pages). Click a key and choose type, target and label; dragging swaps two keys. The key types are explained in [Line keys & busy lamps](linekeys#typen).
- **More settings:** Custom lines in Yealink format as above, for everything else.

![Keys of a template](img/en-phone-template-keys.webp "On the left the keys as on the phone, below them the selected key. On the right the preview with the lines of that key.")

On the right the preview shows at once what the selected phone loads. The lines of the keys you assign are highlighted, and the preview jumps to the key you selected.

**Assign** (expandable below the description):

- **Assigned extensions:** The template applies to every phone of that person. When someone gets a new phone and you assign it to their extension, it loads the same keys and settings automatically. This is usually the best choice.
- **Assigned phones:** The template applies to one particular device, no matter who uses it, for example the phone in the meeting room.

You can also choose the template of an extension in the person's line keys dialog, and that of a phone in the phone's dialog. If a phone has both, the phone's template wins where they set the same thing. An extension's **own keys** override the keys of the templates, key by key (see [Keys from the template](linekeys#vorlage)).

- **Copy** creates a copy of a template with its keys (or of a model's settings) that you can then adapt.
- **Delete:** the phones and extensions keep working without the template.

## Models and firmware {#firmware}
<!-- keywords: firmware, phone update, rom, version -->

The **Models and firmware** table lists all models with the number of phones, number of custom lines and firmware.

- **Upload** takes the firmware file (`.rom`) for a model. The PBX reads the version from the file name. Phones of this model update on their next download.
- ✕ removes the firmware again.

Firmware is available on Yealink's support page for your model.

## Provisioning settings {#einstellungen}

**Settings** at the top right opens the options for all phones:

| Field | Meaning |
|---|---|
| **PBX address for the phones** | The address the phones register with. Empty = the address the phone fetched its configuration from (almost always right). |
| **Transport** | UDP, TCP or TLS for the phones' registration. |
| **Country code** | For example `49`. |
| **Outside line prefix** | Put in front of external numbers from the phonebook, usually `0`. |
| **Time server** | NTP server for the time, for example `pool.ntp.org` or your router. |
| **Time zone (offset)** and **Time zone (name)** | For example `+1` and `Germany(Berlin)`. |
| **Serve configuration on the local network only** | Recommended. Devices from the internet get no configuration. |
| **Find new phones on the network automatically (plug and play)** | Turns plug and play on or off. |

**Create new address** assigns a new secret part of the provisioning address. Useful if the old one got out. Afterwards all phones must be pointed at the new address (update DHCP option 66).

> [!WARNING]
> The configuration files contain the SIP passwords. That's why the address is secret, anyone guessing it is banned after several failed attempts, and with "local network only" nobody from outside can get at it.

## Phone admin password {#admin}

On the right is the **Phone admin password**. Use it to log in as user `admin` to the web interface of a provisioned phone (open the phone's IP address in the browser). **Show** reveals it.

## Other phones {#andere}

Phones from other vendors, softphones and DECT base stations work too. They just aren't set up automatically. Enter the [SIP credentials](extensions#von-hand) by hand.
