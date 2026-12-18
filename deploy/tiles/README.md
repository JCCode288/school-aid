# Map file

The pin map reads `area.pmtiles` from this folder, served by the Go server at `/tiles/area.pmtiles`, so no map request leaves the school.

Make it once per year for the districts the school serves, from a Protomaps daily build:

```sh
pmtiles extract https://build.protomaps.com/<date>.pmtiles area.pmtiles --bbox=<west>,<south>,<east>,<north> --maxzoom=16
```

Without the file the map shows the pin on a plain background with its coordinates. The file is not committed: it is large and its data is OpenStreetMap's (ODbL).
