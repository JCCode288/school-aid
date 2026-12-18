import { useEffect, useRef, useState } from "react";
import { inIndonesia } from "../rules";
import { t } from "../text/id";
import { TextField } from "./kit";

export interface Pin {
  lat: number;
  lon: number;
}

const TILES = "/tiles/area.pmtiles";

async function tilesAvailable(): Promise<boolean> {
  try {
    const r = await fetch(TILES, { method: "HEAD" });
    return r.ok;
  } catch {
    return false;
  }
}

export function MapPin({ value, center, onChange, readOnly }: { value: Pin | null; center?: Pin; onChange?: (p: Pin) => void; readOnly?: boolean }) {
  const box = useRef<HTMLDivElement>(null);
  const [mapReady, setMapReady] = useState<boolean | null>(null);
  const handle = useRef<{ move: (p: Pin) => void } | null>(null);

  useEffect(() => {
    let dead = false;
    let cleanup = () => {};
    (async () => {
      if (!(await tilesAvailable())) return setMapReady(false);
      const [maplibregl, { Protocol }] = await Promise.all([import("maplibre-gl"), import("pmtiles"), import("maplibre-gl/dist/maplibre-gl.css")]);
      if (dead || !box.current) return;
      const protocol = new Protocol();
      maplibregl.addProtocol("pmtiles", protocol.tile);
      const start = value ?? center ?? { lat: -2.5, lon: 118 };
      const map = new maplibregl.Map({
        container: box.current,
        center: [start.lon, start.lat],
        zoom: value || center ? 15 : 4,
        style: {
          version: 8,
          sources: { osm: { type: "vector", url: `pmtiles://${location.origin}${TILES}`, attribution: "© OpenStreetMap" } },
          layers: [
            { id: "bg", type: "background", paint: { "background-color": "#f4efe6" } },
            { id: "water", type: "fill", source: "osm", "source-layer": "water", paint: { "fill-color": "#aad3df" } },
            { id: "buildings", type: "fill", source: "osm", "source-layer": "buildings", paint: { "fill-color": "#d9cfc0" } },
            { id: "roads", type: "line", source: "osm", "source-layer": "roads", paint: { "line-color": "#ffffff", "line-width": 2 } },
          ],
        },
      });
      const marker = new maplibregl.Marker({ color: "#7a1220", draggable: !readOnly });
      if (value) marker.setLngLat([value.lon, value.lat]).addTo(map);
      marker.on("dragend", () => {
        const p = marker.getLngLat();
        onChange?.({ lat: p.lat, lon: p.lng });
      });
      if (!readOnly) {
        map.on("click", (e) => {
          marker.setLngLat(e.lngLat).addTo(map);
          onChange?.({ lat: e.lngLat.lat, lon: e.lngLat.lng });
        });
      }
      handle.current = {
        move: (p) => {
          marker.setLngLat([p.lon, p.lat]).addTo(map);
          map.easeTo({ center: [p.lon, p.lat], zoom: 16 });
        },
      };
      setMapReady(true);
      cleanup = () => {
        map.remove();
        maplibregl.removeProtocol("pmtiles");
      };
    })();
    return () => {
      dead = true;
      cleanup();
    };
    // the map is created once; later changes of the pin are moved through the handle
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (value) handle.current?.move(value);
  }, [value?.lat, value?.lon]); // eslint-disable-line react-hooks/exhaustive-deps

  const [lat, setLat] = useState(value ? String(value.lat) : "");
  const [lon, setLon] = useState(value ? String(value.lon) : "");
  useEffect(() => {
    if (value) {
      setLat(String(value.lat));
      setLon(String(value.lon));
    }
  }, [value?.lat, value?.lon]); // eslint-disable-line react-hooks/exhaustive-deps

  function typed(nextLat: string, nextLon: string) {
    setLat(nextLat);
    setLon(nextLon);
    const a = Number(nextLat.replace(",", "."));
    const b = Number(nextLon.replace(",", "."));
    if (nextLat && nextLon && Number.isFinite(a) && Number.isFinite(b) && inIndonesia(a, b)) onChange?.({ lat: a, lon: b });
  }

  return (
    <div>
      {mapReady !== false && <div ref={box} className="pin-map" aria-label="Peta letak rumah" />}
      {mapReady === false && !readOnly && <p className="muted">{t.home.noMap}</p>}
      {(mapReady === false || !readOnly) && (
        <div className="row" style={{ marginTop: 10 }}>
          <div className="grow">
            <TextField id="lat" label={t.home.lat} inputMode="decimal" value={lat} readOnly={readOnly} onChange={(e) => typed(e.target.value, lon)} />
          </div>
          <div className="grow">
            <TextField id="lon" label={t.home.lon} inputMode="decimal" value={lon} readOnly={readOnly} onChange={(e) => typed(lat, e.target.value)} />
          </div>
        </div>
      )}
    </div>
  );
}
