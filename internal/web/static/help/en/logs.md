# Logs

The log shows what the PBX is doing right now: which phones register, which calls go where, which errors occur. It is the most important tool when something doesn't work.

![The Logs page](img/en-logs.webp "Filters at the top, below the entries with time, level, area and text.")

<!-- keywords: log, logs, log file, troubleshooting, debug, diagnosis, events, messages -->

## Reading the list {#lesen}

Every entry has:

- **Time** to the millisecond,
- **Level**: *Debug* (very detailed), *Info* (normal events), *Warn* (something is unusual) or *Error* (something went wrong). Warnings and errors are highlighted in colour.
- **Area**: which part of the PBX wrote the entry,
- **Text** with details such as number, IP address or error message.

Log texts are always in English and lower case, so they are easy to search and to pass on to support.

| Area | What's in it |
|---|---|
| `core` | start, stop, restart, updates |
| `http` | requests to the web interface |
| `api` | changes through the API |
| `sip` | phone registrations, calls, trunks |
| `rtp` | audio connections, ports, codecs |
| `security` | failed attempts and bans |
| `db` | database |
| `provisioning` | phones fetching their configuration or firmware |
| `backup` | backups and restores |

## Filter and search {#filtern}
<!-- keywords: filter, search, level, area, live -->

- **Search the log:** Shows only entries containing the text, for example an extension (`105`), an IP address or `error`.
- **Area:** Show only one area, for example `sip`.
- **Level:** *Errors only*, *Warnings and errors*, *Info and up* or *Debug and up*.
- **Live:** New entries keep appearing at the top. Turn it off to read in peace without the list moving.

The page keeps the last 5000 entries in memory. Older ones are in the log files.

## Export {#export}

**Export** downloads the currently filtered entries as a text file. Handy for sending them to a colleague or the provider.

## Setting detail levels {#stufen}
<!-- keywords: log level, enable debug, SIP debug, verbose -->

Under **Detail levels** you set what gets recorded at all: one level for all areas and, if you want, a separate one per area ("same as all" uses the general one).

> [!TIP]
> For problems with phones or the provider, set the area `sip` to **Debug**, try again and then look at the log. It shows the complete SIP messages. Set it back afterwards, because debug produces a lot of text.

The change takes effect at once, without a restart.

## Log files {#dateien}
<!-- keywords: download log file, gz, old logs, logs folder -->

Everything is also written to files in the `data\logs` folder, one file per day. Older files are compressed (`.gz`). **Log files** shows the list, a click downloads a file.

How many days the files are kept is set under [Settings → System](settings#allgemein). There you can also choose to show the log in the console window too.

Only administrators can see the log.
