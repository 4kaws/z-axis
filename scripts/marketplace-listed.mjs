// Prints the platforms (alpine-x64, win32-arm64…) that the Visual Studio
// Marketplace lists publicly for one version of an extension, one per line.
// The release workflow uses it to wait until every package it uploaded has
// passed the Marketplace's checks.
//
// Usage: node scripts/marketplace-listed.mjs <publisher.name> <version>
const [id, version] = process.argv.slice(2);
if (!id || !version) {
  console.error('usage: node scripts/marketplace-listed.mjs <publisher.name> <version>');
  process.exit(2);
}

const res = await fetch('https://marketplace.visualstudio.com/_apis/public/gallery/extensionquery', {
  method: 'POST',
  headers: {
    'Content-Type': 'application/json',
    Accept: 'application/json;api-version=7.2-preview.1',
  },
  body: JSON.stringify({
    filters: [{
      criteria: [
        { filterType: 7, value: id }, // the extension's full name
        { filterType: 8, value: 'Microsoft.VisualStudio.Code' },
      ],
    }],
    flags: 0x1, // include versions
  }),
});
if (!res.ok) {
  console.error(`the Marketplace answered ${res.status} ${res.statusText}`);
  process.exit(1);
}
const extensions = (await res.json()).results?.[0]?.extensions ?? [];
const platforms = new Set();
for (const ext of extensions) {
  for (const v of ext.versions ?? []) {
    if (v.version === version) platforms.add(v.targetPlatform ?? 'universal');
  }
}
for (const p of [...platforms].sort()) console.log(p);
