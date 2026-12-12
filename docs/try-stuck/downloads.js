async function downloadAll(urls) {
  const pages = [];
  for (const url of urls) {
    const res = await fetch(url);
    pages.push(await res.text());
  }
  return pages;
}

module.exports = { downloadAll };
