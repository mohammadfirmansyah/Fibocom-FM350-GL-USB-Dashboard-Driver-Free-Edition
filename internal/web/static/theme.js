// Applies the saved theme and language before the first paint (no flash).
(function () {
  try {
    var t = localStorage.getItem('fm350.theme');
    if (t === 'light' || t === 'dark') document.documentElement.setAttribute('data-theme', t);
    document.documentElement.lang = localStorage.getItem('fm350.lang') === 'id' ? 'id' : 'en';
  } catch (e) { /* storage unavailable */ }
})();
