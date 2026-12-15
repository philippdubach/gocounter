// GoCounter tracking script. No cookies, nothing stored in the browser.
// <script defer src="https://stats.example.com/script.js" data-site="example.com"></script>
(() => {
	'use strict'
	const script = document.currentScript
	if (!script || navigator.webdriver) return
	const site = script.dataset.site || location.hostname
	const endpoint = new URL('/api/event', script.src).href
	const local = /^(localhost|127\.|10\.|192\.168\.|\[::1\]|$)/.test(location.hostname)
	let skip = false
	try { skip = localStorage.getItem('gocounter-skip') === '1' } catch {}
	if (skip || (local && !('allowLocal' in script.dataset))) return

	const idleAfter = 60_000 // Stop counting reading time after this long without input.

	// waiting  prerendered and not shown yet. Nothing is sent.
	// reading  a view is counted and its reading time runs.
	// moving   the app changed the path and may change it again. Time stands still.
	//
	//   waiting -> reading <-> moving
	//
	// Hidden, idle and left are not states here: the browser and the clock know.
	let state = 'waiting'
	let view, path, seconds, scroll, sent, lastInput, lastTick, settling

	const send = data => {
		const body = JSON.stringify({s: site, v: view, ...data})
		if (!navigator.sendBeacon?.(endpoint, body))
			fetch(endpoint, {method: 'POST', body, keepalive: true, mode: 'no-cors'}).catch(() => {})
	}

	const measure = () => {
		if (state !== 'reading') return
		const now = Date.now()
		if (!document.hidden && now - lastInput < idleAfter) seconds += Math.min(now - lastTick, 2000) / 1000
		lastTick = now
		// Measure the article when there is one, so comments and footers don't count.
		const all = document.querySelectorAll('article')
		const r = (all.length === 1 ? all[0] : document.documentElement).getBoundingClientRect()
		if (!document.hidden && r.height > 0)
			scroll = Math.max(scroll, Math.min(100, Math.round((innerHeight - r.top) / r.height * 100)))
	}

	// Sent each time the page is hidden; the server keeps the highest values.
	const flush = () => {
		const d = Math.round(seconds), reading = d + ' ' + scroll
		if (reading === sent) return
		sent = reading
		send({k: 'engage', d, y: scroll})
	}

	const start = ref => {
		state = 'reading'
		const q = new URLSearchParams(location.search)
		view = Array.from(crypto.getRandomValues(new Uint8Array(12)), b => b.toString(16).padStart(2, '0')).join('')
		path = location.pathname
		seconds = scroll = 0
		sent = ''
		lastInput = lastTick = Date.now()
		send({k: 'view', p: path, t: document.title, r: ref, w: innerWidth,
			us: q.get('utm_source') || q.get('ref') || '', uc: q.get('utm_campaign') || ''})
	}

	// Single-page apps: a new path is a new view. Wait a moment for the new title,
	// and for redirects: a path that was only passed through is not a view.
	const move = () => {
		if (state === 'reading' && location.pathname !== path) {
			flush()
			state = 'moving'
		}
		if (state !== 'moving') return
		clearTimeout(settling)
		settling = setTimeout(settle, 100)
	}
	const settle = () => {
		if (state !== 'moving') return
		clearTimeout(settling)
		if (location.pathname !== path) return start('')
		state = 'reading' // Straight back to where we were: the same view goes on.
		lastTick = Date.now()
	}
	for (const name of ['pushState', 'replaceState']) {
		const original = history[name]
		history[name] = function () {
			measure()
			const result = original.apply(this, arguments)
			move()
			return result
		}
	}
	addEventListener('popstate', move)

	// gocounter('signup'), or <button data-gocounter-event="signup">.
	window.gocounter = name => {
		if (state !== 'waiting' && name) send({k: 'event', n: String(name), p: location.pathname, t: document.title, w: innerWidth})
	}
	document.addEventListener('click', e => {
		const el = e.target instanceof Element && e.target.closest('[data-gocounter-event]')
		if (el) window.gocounter(el.dataset.gocounterEvent)
	}, true)

	const begin = () => {
		start(document.referrer)
		for (const type of ['scroll', 'pointermove', 'pointerdown', 'keydown'])
			addEventListener(type, () => { lastInput = Date.now() }, {passive: true, capture: true})
		setInterval(measure, 1000)
		const leave = () => {
			settle() // This may be the last chance to count a page just opened.
			flush()
		}
		document.addEventListener('visibilitychange', () => {
			if (document.hidden) leave()
			else lastInput = lastTick = Date.now()
		})
		addEventListener('pagehide', leave)
		// The browser brought the page back from its back/forward cache.
		addEventListener('pageshow', e => { if (e.persisted) start('') })
	}
	if (document.prerendering) document.addEventListener('prerenderingchange', begin, {once: true})
	else begin()
})()
