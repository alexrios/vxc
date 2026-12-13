try {
  const platform = navigator.userAgentData?.platform || navigator.platform || navigator.userAgent;
  const flags = document.documentElement.dataset;
  flags.platform = /mac|iphone|ipad/i.test(platform) ? 'mac' : 'other';
  if (location.search.length > 1) flags.query = '';

  const christmas = new URLSearchParams(location.search).get('christmas');
  if (christmas === '1' || (christmas !== '0' && new Date().getMonth() === 11)) {
    flags.christmas = '';
  }
} catch {}
