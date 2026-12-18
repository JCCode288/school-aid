import { useEffect, useRef, useState } from "react";
import { importLibrary, setOptions } from "@googlemaps/js-api-loader";
import { $api } from "../api/client";
import { inIndonesia } from "../rules";
import { t } from "../text/id";
import { TextField } from "./kit";

export interface Pin {
  lat: number;
  lon: number;
}

const INDONESIA = { lat: -2.5, lng: 118 };
let configured = false;

async function loadMaps(key: string) {
  if (!configured) {
    setOptions({ key, v: "weekly", language: "id", region: "ID" });
    configured = true;
  }
  const [{ Map }, { Marker }] = await Promise.all([importLibrary("maps"), importLibrary("marker")]);
  return { Map, Marker };
}

export function MapPin({ value, center, onChange, readOnly, satellite }: { value: Pin | null; center?: Pin; onChange?: (p: Pin) => void; readOnly?: boolean; satellite?: boolean }) {
  const config = $api.useQuery("get", "/map-config");
  const key = config.data?.key ?? "";
  const box = useRef<HTMLDivElement>(null);
  const [mapReady, setMapReady] = useState<boolean | null>(null);
  const handle = useRef<{ move: (p: Pin) => void } | null>(null);
  const latest = useRef({ value, center, onChange });
  latest.current = { value, center, onChange };

  useEffect(() => {
    if (config.isLoading) return;
    if (!key) {
      setMapReady(false);
      return;
    }
    let dead = false;
    (async () => {
      try {
        const { Map, Marker } = await loadMaps(key);
        if (dead || !box.current) return;
        const start = latest.current.value ?? latest.current.center;
        const map = new Map(box.current, {
          center: start ? { lat: start.lat, lng: start.lon } : INDONESIA,
          zoom: start ? 17 : 4,
          mapTypeId: satellite ? "hybrid" : "roadmap",
          mapTypeControl: Boolean(readOnly),
          streetViewControl: false,
          fullscreenControl: false,
          gestureHandling: "greedy",
        });
        const marker = new Marker({ map: start && latest.current.value ? map : null, position: start ? { lat: start.lat, lng: start.lon } : undefined, draggable: !readOnly });
        const place = (lat: number, lon: number) => {
          marker.setPosition({ lat, lng: lon });
          marker.setMap(map);
          latest.current.onChange?.({ lat, lon });
        };
        if (!readOnly) {
          map.addListener("click", (e: google.maps.MapMouseEvent) => e.latLng && place(e.latLng.lat(), e.latLng.lng()));
          marker.addListener("dragend", () => {
            const p = marker.getPosition();
            if (p) latest.current.onChange?.({ lat: p.lat(), lon: p.lng() });
          });
        }
        handle.current = {
          move: (p) => {
            marker.setPosition({ lat: p.lat, lng: p.lon });
            marker.setMap(map);
            map.panTo({ lat: p.lat, lng: p.lon });
            map.setZoom(17);
          },
        };
        setMapReady(true);
      } catch {
        if (!dead) setMapReady(false);
      }
    })();
    return () => {
      dead = true;
      handle.current = null;
    };
  }, [key, config.isLoading, satellite, readOnly]);

  useEffect(() => {
    if (value) handle.current?.move(value);
  }, [value?.lat, value?.lon]);

  const [lat, setLat] = useState(value ? String(value.lat) : "");
  const [lon, setLon] = useState(value ? String(value.lon) : "");
  useEffect(() => {
    if (value) {
      setLat(String(value.lat));
      setLon(String(value.lon));
    }
  }, [value?.lat, value?.lon]);

  function typed(nextLat: string, nextLon: string) {
    setLat(nextLat);
    setLon(nextLon);
    const a = Number(nextLat.replace(",", "."));
    const b = Number(nextLon.replace(",", "."));
    if (nextLat && nextLon && Number.isFinite(a) && Number.isFinite(b) && inIndonesia(a, b)) onChange?.({ lat: a, lon: b });
  }

  return (
    <div>
      {mapReady !== false && <div ref={box} className="h-70 rounded-card border-2 border-line overflow-hidden" aria-label="Peta letak rumah" />}
      {mapReady === false && !readOnly && <p className="text-muted-foreground">{t.home.noMap}</p>}
      {(mapReady === false || !readOnly) && (
        <div className="flex flex-wrap items-center gap-3" style={{ marginTop: 10 }}>
          <div className="flex-1">
            <TextField id="lat" label={t.home.lat} inputMode="decimal" value={lat} readOnly={readOnly} onChange={(e) => typed(e.target.value, lon)} />
          </div>
          <div className="flex-1">
            <TextField id="lon" label={t.home.lon} inputMode="decimal" value={lon} readOnly={readOnly} onChange={(e) => typed(lat, e.target.value)} />
          </div>
        </div>
      )}
    </div>
  );
}
