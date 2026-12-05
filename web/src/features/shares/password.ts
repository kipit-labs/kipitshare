// Passwords the New share dialog generates: easy to read out (4 words) or to paste (12 characters with no look-alikes).

/** Short words, easy to spell and to say: 4 of them are 32 bits, plenty against a share locked at its 20th wrong try. */
const WORDS = (
  "acid acre aged also arch area army atom aunt avid axis baby back bake bald ball band bank barn base bath bead beam " +
  "bean bear beef bell belt bend bike bird bite blue boat body bold bolt bone book boot born boss bowl bulb bush busy " +
  "cake calm camp cape card care cart case cash cave cell chef chin chip city clay clip club coal coat code coin cold " +
  "cook cool copy cord corn cost crab crew crop cube cure cute dark dash data dawn deal deck deep deer desk dial dice " +
  "dime dish dock dome door dose dove down drum duck dune dust duty each east easy echo edge epic even exit face fact " +
  "fair farm fast fawn fern film fine fire firm fish five flag flat foam fold folk food fork form fort four free frog " +
  "fuel full fund gate gear gift glad glow glue goal gold golf good gown grid grin gulf hail hair half hall hand harp " +
  "hawk heat herb hero hike hill hint hive hold home hood hook hope horn host hour huge hunt idea inch iron item jade " +
  "jazz jeep join joke judo jump jury keen kelp kept kite kiwi knee knot lake lamb lamp land lane lava lawn leaf lens " +
  "lime line lion list loaf lock loft logo loop luck lute mail mane mask math maze meal melt menu mild milk mint mode " +
  "moon moss moth mule nest news nose note oath oboe omen open oval oven pace pack page palm park path peak pear pine " +
  "pink pipe plan play plum poem pole pond pony pool port quiz raft rain ramp reef rice ring road rock roof rope rose " +
  "ruby sail salt sand seal seed ship shoe silk snow soap sock sofa song soup star stem surf swan tape taxi team tent"
).split(" ");

/** No 0/O/o, 1/l/I/i: nothing to mistake when copied by hand. */
const CHARS = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789";

/** A uniform random integer in [0, n). */
function below(n: number): number {
  const limit = Math.floor(0x1_0000_0000 / n) * n; // rejection keeps it uniform
  const v = new Uint32Array(1);
  do crypto.getRandomValues(v);
  while (v[0] >= limit);
  return v[0] % n;
}

export type PasswordKind = "words" | "chars";

export function generatePassword(kind: PasswordKind): string {
  if (kind === "words") return Array.from({ length: 4 }, () => WORDS[below(WORDS.length)]).join("-");
  return Array.from({ length: 12 }, () => CHARS[below(CHARS.length)]).join("");
}

export const passwordAlphabet = { words: WORDS, chars: CHARS };
