// Added to a page by browser_test.go. Uses the viewer the way a person would and posts to
// /result what went wrong. errors is filled by the script that runs before the viewer's own.
(async () => {
  const errors = window.testErrors;
  let step = 'load';
  window.testStep = () => step;
  const check = (ok, what) => { if (!ok) errors.push(`${step}: ${what}`); };
  const $ = id => document.getElementById(id);
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const until = async (cond, what) => {
    for (let i = 0; i < 200; i++) { if (cond()) return true; await sleep(50); }
    check(false, 'timed out waiting for ' + what);
    return false;
  };
  const key = code => document.body.dispatchEvent(new KeyboardEvent('keydown', { code, bubbles: true, cancelable: true }));
  const mouse = (type, x, y) => {
    const r = canvas.getBoundingClientRect();
    canvas.dispatchEvent(new MouseEvent(type, { bubbles: true, cancelable: true, button: 0,
      clientX: r.left + x * r.width, clientY: r.top + y * r.height }));
  };
  const sweep = () => { for (let y = 0.05; y < 1; y += 0.1) for (let x = 0.05; x < 1; x += 0.1) mouse('mousemove', x, y); };
  const scrub = v => { $('timeline').value = v; $('timeline').dispatchEvent(new Event('input')); };
  const pixels = () => canvas.toDataURL();
  const strip = () => [...document.querySelectorAll('.rnd-btn')];

  try {
    if (!await until(() => DEMO && radarReady && (!DEMO.has_lower || radarLowerReady), 'the data and the radar')) return;
    const n = DEMO.rounds.length;
    check($('map-name').textContent === DEMO.map, 'map name is ' + $('map-name').textContent);
    check(strip().length === n, strip().length + ' rounds in the strip');
    check(canvas.width > 200, 'canvas is ' + canvas.width + ' px wide');
    const seen = new Set(ctx.getImageData(0, 0, canvas.width, canvas.height).data);
    check(seen.size > 50, 'the map is blank');

    step = 'play';
    const before = pixels();
    document.querySelectorAll('.spd-btn')[4].click();
    $('play-btn').click();
    await until(() => framePos > 3, 'playback to move');
    check(pixels() !== before, 'nothing moved on the map');
    key('Space');
    check(!playing, 'still playing');

    for (let i = 0; i < n; i++) {
      step = 'round ' + (i + 1);
      strip()[i].click();
      check(roundIdx === i, 'the strip opened round ' + (roundIdx + 1));
      for (let v = 0; v <= 1000; v += 10) scrub(v);
      check($('killfeed').children.length > 0, 'the kill feed is empty');
      check($('hp-ct').textContent && $('hp-t').textContent, 'the player panel is empty');
      sweep();
    }

    step = 'level';
    if (DEMO.has_lower) {
      const upper = pixels();
      $('level-btn').click();
      check(pixels() !== upper, 'the lower level looks the same');
      $('level-btn').click();
    }

    step = 'zoom and draw';
    canvas.dispatchEvent(new WheelEvent('wheel', { deltaY: -300, cancelable: true, clientX: 300, clientY: 300 }));
    check(zoom > 1, 'did not zoom in');
    mouse('mousedown', 0.5, 0.5); mouse('mousemove', 0.6, 0.6); mouse('mouseup', 0.6, 0.6);
    mouse('dblclick', 0.5, 0.5);
    key('KeyD');
    mouse('mousedown', 0.2, 0.2); mouse('mousemove', 0.4, 0.3); mouse('mouseup', 0.4, 0.3);
    check(strokes.length === 1, strokes.length + ' strokes');
    key('KeyC'); key('KeyD');

    step = 'round buttons';
    strip()[0].click();
    key('ArrowRight'); key('ArrowLeft');

    step = 'filter';
    key('KeyF');
    for (let i = 0; ; i++) {
      const b = [...document.querySelectorAll('#filter-bar .mode-btn:not(#filter-btn)')][i];
      if (!b) { check(i > 0, 'no filter buttons'); break; }
      if (!b.disabled) { b.click(); key('ArrowRight'); }
    }
    key('KeyF');

    strip()[0].click();
    key('KeyS');
    await until(() => stack.pick || stack.on, 'stacked rounds');
    const views = new Set();
    for (let p = 0; p < DEMO.players.length; p++) {
      if (p === 0) enterStack(0, 'CT');
      else { $('stack-player').value = p; $('stack-player').dispatchEvent(new Event('change')); }
      for (const side of ['stk-ct', 'stk-t']) {
        if ($(side).disabled) continue;
        $(side).click();
        for (const view of ['rounds', 'util', 'duel']) {
          step = `stack, player ${p + 1}, ${side}, ${view}`;
          $('stk-v-' + view).click();
          if (view === 'rounds') for (let v = 0; v <= 1000; v += 50) scrub(v);
          sweep();
          if (stack.hits.length) views.add(view);
        }
        $('util-from').value = 3; $('util-from').dispatchEvent(new Event('input'));
        $('util-from').value = 0; $('util-from').dispatchEvent(new Event('input'));
      }
      check(stack.on && stack.pidx === p, 'the mode is not on this player');
    }
    check(views.size === 3, 'only these views drew something: ' + [...views]);

    step = 'leave the stack';
    $('stk-v-rounds').click();
    document.querySelector('.stk-row').click();
    key('KeyS');
    check(!stack.on, 'still in the mode');
    await sleep(100);  // let the last frames and tasks run
  } catch (e) {
    errors.push(`${step}: ${e.stack || e}`);
  } finally {
    await fetch('/result', { method: 'POST', body: JSON.stringify(errors) });
  }
})();
