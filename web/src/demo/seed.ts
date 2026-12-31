// The demo's made-up files and shares, entered through the app's own requests: the server checks them as it does
// anyone's. Its clock goes from a month ago to now meanwhile, so they have a past.
import i18n from "@/i18n";
import { api, request, type LibraryFile, type NewShare, type Share } from "@/lib/api";
import { create, send } from "@/lib/tus";

import type { Order } from "./protocol";
import { floor, landscape, pdf, text, tune } from "./samples";

const HOUR = 3_600_000;
const DAY = 24;

export async function seed(order: (o: Order) => Promise<unknown>) {
  const say = (en: string, french: string) => (i18n.language === "fr" ? french : en);
  /** Sets the server's clock to that many hours ago. */
  const ago = (hours: number) => order({ ago: hours * HOUR });
  const upload = async (name: string, data: ArrayBuffer) => {
    const file = new File([data], name);
    await send(await create(file), file, { signal: new AbortController().signal, onProgress: () => {} });
  };
  const fileOf = async (path: string) => (await api.files()).find((f: LibraryFile) => f.path === path)!.id;
  const share = (s: Omit<NewShare, "deleteFileOnEnd" | "expiresIn">, days: number) => api.createShare({ ...s, expiresIn: days * DAY * 3600, deleteFileOnEnd: false });
  /** Someone at ip opens the share and takes all of it. Seven hours before now at the latest: the visitor isn't to
   * find it unlocked, and a recipient's access lasts six. */
  const visit = async (s: Share, ip: string, password = "") => {
    const headers = { "X-Real-IP": ip };
    const res = await fetch(`${s.url}/unlock`, { method: "POST", headers, body: JSON.stringify({ password }) });
    if (res.ok) await fetch(`${s.url}/file`, { headers });
  };

  const walk = say("Coast walk", "Balade côtière");
  const choir = say("Choir", "Chorale");
  const plans = say("Site plans.pdf", "Plans du chantier.pdf");
  const draft = say("Poster, first draft.pdf", "Affiche, premier jet.pdf");
  const poster = say("Exhibition poster.pdf", "Affiche de l'expo.pdf");
  const song = say("Evening song.wav", "Chant du soir.wav");
  const photos = await Promise.all([0, 1, 2, 3, 4, 5].map((i) => landscape(i)));
  const views = [say("Lighthouse at dusk", "Phare au crépuscule"), say("Morning trail", "Sentier du matin"), say("Last light", "Dernière lumière"), say("The bay", "La baie"), say("Before the rain", "Avant la pluie"), say("Red evening", "Soir rouge")];
  /** Copied onto the server's disk by then. */
  const copy = (path: string, data: ArrayBuffer, hours: number) => order({ path: `/data/library/${path}`, data, at: Date.now() - hours * HOUR });
  /** What was copied is listed once it has held still, as anywhere. */
  const settle = async (hours: number) => {
    await ago(hours);
    await ago(hours - 0.01);
  };

  // Made up on each visit, for an account that goes with the tab: no one could use it.
  await request("/auth/setup", { method: "POST", body: JSON.stringify({ setupToken: "demo", email: "ana@example.com", name: "Ana", password: crypto.randomUUID() }) });
  await request("/me", { method: "PATCH", body: JSON.stringify({ language: i18n.language }) });

  await copy(`${walk}/${say("Route", "Itinéraire")}.txt`, text(say("Day 1: the lighthouse, 14 km\nDay 2: the bay, 11 km\nDay 3: back along the cliffs, 16 km\n", "Jour 1 : le phare, 14 km\nJour 2 : la baie, 11 km\nJour 3 : retour par les falaises, 16 km\n")), 27 * DAY);
  for (const [i, photo] of photos.entries()) await copy(`${walk}/${views[i]}.jpg`, photo.slice(0), 27 * DAY);
  await settle(26 * DAY);
  await ago(24 * DAY);
  await upload(draft, pdf(say("Light on the coast", "Lumières de la côte"), [say("First draft", "Premier jet")], photos[5]));
  const draftShare = await share({ fileId: await fileOf(draft), maxDownloads: 5 }, 7);
  await ago(23 * DAY);
  await visit(draftShare, "198.51.100.24");

  for (const [i, name] of [song, say("Harbour round.wav", "Canon du port.wav")].entries()) await copy(`${choir}/${name}`, tune(64 + i * 24, i * 3), 16 * DAY);
  await copy(`${choir}/${say("Rehearsal notes", "Notes de répétition")}.txt`, text(say("Altos: breathe before bar 12.\nEveryone: softer at the end.\n", "Altos : respirer avant la mesure 12.\nTout le monde : plus doux à la fin.\n")), 16 * DAY);
  await settle(15 * DAY);
  await ago(12 * DAY);
  await upload(poster, pdf(say("Light on the coast", "Lumières de la côte"), [say("Photographs, town library, free entry", "Photographies, bibliothèque municipale, entrée libre")], photos[2]));
  const posterShare = await share({ fileId: await fileOf(poster), maxDownloads: 2, displayName: say("Poster for the printer", "Affiche pour l'imprimeur") }, 30);
  await ago(11 * DAY);
  await visit(posterShare, "203.0.113.80");

  await ago(9 * DAY);
  const walkShare = await share({ folder: walk, password: "kiwi-moss-lamp-raft" }, 30);
  await ago(8.5 * DAY);
  await visit(walkShare, "203.0.113.7", "kiwi-moss-lamp-raft");
  await ago(8 * DAY);
  await visit(posterShare, "203.0.113.80");
  await ago(6 * DAY);
  await visit(walkShare, "198.51.100.140", "kiwi moss lamp raft");
  await visit(walkShare, "198.51.100.140", "kiwi-moss-lamp-raft");

  await ago(4 * DAY);
  const rooms = say("Living room|Kitchen|Workshop|Bedroom|Hall", "Séjour|Cuisine|Atelier|Chambre|Entrée").split("|");
  await upload(plans, pdf(say("Site plans, ground floor", "Plans du chantier, rez-de-chaussée"), [say("Scale 1:100", "Échelle 1:100")], await floor(rooms)));
  const plansShare = await share({ fileId: await fileOf(plans), maxDownloads: 3 }, 7);
  await ago(3 * DAY);
  await visit(plansShare, "192.0.2.61");
  const songShare = await share({ fileId: await fileOf(`${choir}/${song}`), password: "plum-harp-sand-wren", maxDownloads: 10 }, 14);
  await ago(2 * DAY);
  await visit(songShare, "203.0.113.12", "plum-harp-sand-wren");
  await visit(walkShare, "203.0.113.55", "kiwi-moss-lamp-raft");
  await ago(9);
  await visit(songShare, "198.51.100.77", "plum-harp-sand-wren");

  await ago(2);
  await upload(say("The bay, wide.jpg", "La baie en grand.jpg"), await landscape(9, 5000, 1700));
  await api.createToken(say("nightly backup", "sauvegarde de nuit"));
  await ago(0);
}
