# Using the interface

Every page of the interface is built the same way. Once you know this chapter, you will find your way around everywhere.

## Signing in and out {#anmelden}
<!-- keywords: login, logout, sign in, sign out, forgot password, session, locked out -->

![The sign-in page](img/en-login.webp "Sign in with username and password. The language can be chosen at the bottom.")

- Sign in with your username and password. Users are managed by an administrator under [Settings → Users](users).
- **Sign out** is at the bottom of the sidebar.
- The sign-in stays in the browser until you sign out or the session expires after 12 hours. Then the PBX shows the sign-in page again.
- After too many wrong passwords the PBX bans the IP address for a while. See [Security](security). On the PBX's own PC (127.0.0.1) you are never banned.

> [!TIP]
> Forgot your password? Another administrator can set a new one under Settings → Users. If there is none, the password cannot be recovered. So it's best to create a second administrator right away and keep the passwords in a safe place.

## The sidebar {#seitenleiste}
<!-- keywords: menu, navigation, sidebar, collapse, expand -->

On the left is the sidebar with all pages, split into **Overview**, **Telephony** and **System**. The active page is highlighted in blue.

![The dashboard with the sidebar](img/en-dashboard.webp "Sidebar on the left, content on the right. At the bottom: language, live indicator, collapse and sign out.")

At the bottom of the sidebar you find:

- **Language:** The interface is available in ten languages. The choice is saved for your user.
- **Live indicator:** "Live" (green) means the page receives changes at once, e.g. when a phone rings. "Disconnected" (grey) means the connection is interrupted. The page reconnects by itself.
- **Collapse menu:** Makes the sidebar narrow, with icons only. Hover over an icon to see its name. The browser remembers the setting.
- **Sign out.**

![Collapsed sidebar](img/en-sidebar-collapsed.webp "Collapsed, there is more room for tables.")

## On a phone and in narrow windows {#handy}
<!-- keywords: smartphone, tablet, mobile, hamburger -->

If the window is narrower than 900 pixels, the sidebar disappears. The ☰ button at the top left opens it as a drop-down menu. Tapping a page, the dark background or the [[Esc]] key closes it again.

![Menu on a phone](img/en-sidebar-phone.webp "On a phone the menu slides over the content.")

## Pages, lists and dialogs {#seiten}
<!-- keywords: dialog, edit, save, delete, cancel, table -->

- Every page starts with a **title**, a short explanation and, on the right, the most important buttons, such as **New extension**. Next to them is the **Help** button, which leads to the matching chapter.
- **Lists** show the entries. **Edit** opens a dialog.
- In **dialogs** you save with **Save**. **Cancel** or [[Esc]] closes without changes. **Delete** is at the bottom left and asks first.
- If an entry is invalid, the error message appears in red in the dialog, for example that a number is already taken.
- Short confirmations such as "Saved" appear at the bottom for a few seconds.
- Empty lists show Rufus with a hint about what you can create there.

## Live updates {#live}
<!-- keywords: real time, refresh, reload, websocket -->

You never need to reload. Phone status, active calls, queues, new messages, trunk status, bans and backups update by themselves. This works through a permanent connection to the PBX (WebSocket). If the sidebar shows "Disconnected", the PBX cannot be reached or is restarting.

## Keyboard and accessibility {#tastatur}
<!-- keywords: keyboard, screen reader, accessibility, a11y, tab -->

- All features can be reached with the keyboard ([[Tab]], [[Enter]], [[Esc]]).
- The first [[Tab]] on a page shows the "Skip to content" link.
- [[?]] opens the help for the current page.
- The interface is checked for contrast, labels and screen readers (WCAG 2 AA).

## "Page not found" {#nicht-gefunden}

Rufus searches in vain when the address doesn't exist or your role may not see the page (for example the settings with the Viewer role). The button takes you back to the overview.
