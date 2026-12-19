# Third-party notices

Harbour is licensed under the AGPL-3.0 ([LICENSE](LICENSE)). This repository also contains the following files that come from others. Go modules and npm packages are not listed here: each carries its own licence, and their names and versions are in `backend/go.mod`, `frontend/package.json` and the lockfiles.

## Literata

- File: `frontend/public/fonts/literata-variable.woff2`, version 3.103, unmodified from the npm package `@fontsource-variable/literata`.
- Copyright 2017 The Literata Project Authors (https://github.com/googlefonts/literata)
- Licence: SIL Open Font License 1.1. The full text is in [frontend/public/fonts/literata-LICENSE.txt](frontend/public/fonts/literata-LICENSE.txt) and is served next to the font. It is also at https://scripts.sil.org/OFL.

## Dutch school holidays

- File: `backend/internal/holidays/school-nl.json`, made by `scripts/gen-school-holidays.mjs`.
- Source: the open data of the Dutch government, https://opendata.rijksoverheid.nl/v1/infotypes/schoolholidays, published by the Ministerie van Onderwijs, Cultuur en Wetenschap.
- Licence: CC0 1.0 Universal (https://creativecommons.org/publicdomain/zero/1.0/).

## Windows time zone names

- Files: `scripts/data/windowsZones.xml`, unmodified from release 49 of the Unicode CLDR project, and `backend/internal/recur/windowszones_generated.go`, made from it by `scripts/gen-windowszones.mjs`.
- Source: https://github.com/unicode-org/cldr/blob/release-49/common/supplemental/windowsZones.xml
- Copyright © 1991-2013 Unicode, Inc.
- Licence: Unicode License v3, https://www.unicode.org/license.txt. The notice in the file's header is kept.

## Frameer

`frontend/frameer` is a git submodule with the UI kit that Harbour shares with other apps. Its licence and notices are in its own repository, https://github.com/jessevl/frameer.
