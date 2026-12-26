# Stackkeeper web interface

Go embeds these files into the server binary. Rebuild Stackkeeper after editing the interface. No frontend build tools or CDN access are required.

- `login.html` contains the sign-in form and language selector.
- `index.html` and `style.css` define the dashboard and system-based theme.
- `app.js` handles stack actions, file editing and streamed output.
- `language.js` contains the Russian translations for the dashboard.
- `terminal.js` renders ANSI colors using text nodes.
