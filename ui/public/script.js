// GoCounter tracking script. No cookies, nothing stored in the browser.
// <script defer src="https://stats.example.com/script.js" data-site="example.com"></script>
(() => {
	'use strict'
	const w = window, d = document
	// An element with a name or an id is a property of window or document too, and
	// readers may post some on the page. They hide the browser's own properties,
	// which are still on the prototypes.
	const listen = (...args) => EventTarget.prototype.addEventListener.apply(d, args)
	const find = selector => Document.prototype.querySelectorAll.call(d, selector)
	const element = v => v instanceof Node || v instanceof HTMLCollection || v?.window === v // The last is a frame.
	const near = (el, selector) => el instanceof Element && Element.prototype.closest.call(el, selector) // Fields hide a form's own.
	const say = (el, name) => Element.prototype.getAttribute.call(el, name)
	const real = name => element(d[name]) ? Object.getOwnPropertyDescriptor(Document.prototype, name)?.get.call(d) : d[name]
	// Some programs that load scripts later put the tag there themselves.
	const script = d.currentScript instanceof HTMLScriptElement ? d.currentScript : real('currentScript')
	// Browsers that a program drives, by the marks it leaves: PhantomJS, Nightmare,
	// Selenium. Not window.phantom, which a wallet with many users has as well.
	const marks = [w.callPhantom, w._phantom, w.__nightmare, d.__selenium_unwrapped, d.__webdriver_evaluate, d.__driver_evaluate]
	if (!script || navigator.webdriver || marks.some(v => v && !element(v))) return
	const site = script.dataset.site || location.hostname
	// data-endpoint is for sites that serve a copy of this file themselves.
	let endpoint
	try { endpoint = new URL(script.dataset.endpoint || '/api/event', script.src).href } catch { return }
	const local = /^(localhost|127\.|10\.|192\.168\.|\[::1\]|$)/.test(location.hostname)
	// The owner leaves a device out by opening the link from Settings, which has
	// the site's token in the fragment. The server checks it before anything is
	// stored, so a bare #gocounter-skip link does nothing.
	const skipHash = /^#gocounter-(skip|count)=([0-9a-f]{64})$/.exec(location.hash)
	const skipURL = /\/api\/event(?=[?#]|$)/.test(endpoint) ? endpoint.replace(/\/api\/event(?=[?#]|$)/, '/api/skip') : new URL('/api/skip', script.src).href
	const applySkip = done => {
		if (!skipHash) return done()
		const ask = new URL(skipURL)
		ask.searchParams.set('site', site)
		ask.searchParams.set('token', skipHash[2])
		fetch(ask.href).then(r => {
			if (r.status !== 204) return // Sites that serve a copy may answer 200 to anything.
			try {
				if (skipHash[1] === 'skip') localStorage.setItem('gocounter-skip', '1')
				else localStorage.removeItem('gocounter-skip')
				// So that the address, if shared, does not take the token along.
				history.replaceState(history.state, '', location.pathname + location.search)
			} catch {}
		}).catch(() => {}).then(done)
	}

	applySkip(() => {
	let skip = false
	try { skip = localStorage.getItem('gocounter-skip') === '1' } catch {}
	if (skip || (local && !('allowLocal' in script.dataset))) return

	// Query parameters that make a different page: data-params="id,page".
	const params = (script.dataset.params || '').split(',').map(p => p.trim()).filter(Boolean)

	// What not to measure: data-omit="reading,speed".
	const omit = (script.dataset.omit || '').split(',').map(o => o.trim())
	const reading = !omit.includes('reading')

	// What the owner says about the page: data-field-author="Ann". | separates several values.
	const given = {}
	for (const {name, value} of script.attributes)
		if (name.startsWith('data-field-')) given[name.slice(11)] = value

	const idleAfter = 60_000 // Stop counting reading time after this long without input.

	// waiting  prerendered and not shown yet, or with data-wait="person" not touched
	//          yet. Nothing is sent.
	// reading  a view is counted and its reading time runs.
	// skipped  gocounterPage said not to count this page. Nothing is sent.
	// moving   the app changed the address and may change it again. Time stands still.
	//
	//   waiting -> reading or skipped <-> moving
	//
	// Hidden, idle and left are not states here: the browser and the clock know.
	let state = 'waiting'
	let view, address, page, title, fields, canonical, seconds, scroll, sent, lastInput, lastTick, settling

	const send = data => {
		const body = JSON.stringify({s: site, v: view, ...data})
		let queued = false
		try { queued = navigator.sendBeacon?.(endpoint, body) } catch {} // An extension may have replaced it.
		if (!queued)
			fetch(endpoint, {method: 'POST', body, keepalive: true, mode: 'no-cors'}).catch(() => {})
	}

	// path with only the parameters in data-params. Values in the address win;
	// a canonical link may supply a listed parameter that the address leaves out.
	const withParams = (path, query) => {
		const q = new URLSearchParams(), all = new URLSearchParams(location.search), from = new URLSearchParams(query)
		for (const p of params) {
			const value = all.has(p) ? all.get(p) : from.has(p) ? from.get(p) : null
			if (value !== null) q.set(p, value)
		}
		return path + (String(q) && '?' + q)
	}
	const here = () => withParams(location.pathname, '')

	// The page's own name for itself, if it has one on this site. Some apps keep the
	// first page's link on every page, so after a move only a changed link counts.
	const pageName = () => {
		const link = find('link[rel="canonical"][href]')[0]
		const before = canonical
		canonical = link ? link.getAttribute('href') : ''
		if (!canonical || canonical === before) return here()
		try {
			const u = new URL(canonical, location.href), bare = h => h.replace(/^www\./, '')
			if (bare(u.hostname) === bare(location.hostname)) return withParams(u.pathname, u.search)
		} catch {}
		return here()
	}

	// The site can change what is counted: gocounterPage = ({path, title}) => ({path: '/404'}),
	// or say more about the page: ({fields: {author: 'Ann', topic: ['Go', 'SQL']}}).
	// What it leaves out stays as it is; false means not to count the page.
	const custom = () => {
		let own
		try { own = window.gocounterPage?.({path: page, title: real('title')}) } catch {}
		if (own?.path) page = String(own.path)
		title = own?.title ? String(own.title) : real('title')
		fields = {...given}
		try {
			for (const [name, value] of Object.entries(own?.fields || {}))
				fields[name] = Array.isArray(value) ? value.join('|') : String(value ?? '')
		} catch {}
		return own !== false
	}

	const measure = () => {
		if (!reading || state !== 'reading') return
		const now = Date.now()
		if (!real('hidden') && now - lastInput < idleAfter) seconds += Math.min(now - lastTick, 2000) / 1000
		lastTick = now
		// Measure the article when there is one, so comments and footers don't count.
		const all = find('article')
		const r = (all.length === 1 ? all[0] : find(':root')[0]).getBoundingClientRect()
		if (!real('hidden') && r.height > 0)
			scroll = Math.max(scroll, Math.min(100, Math.round((innerHeight - r.top) / r.height * 100)))
	}

	// How fast the page was, in the browser's own terms: milliseconds until its
	// largest part was on screen (lcp) and everything had loaded (load), the slowest reaction to an input (inp), how
	// far things jumped about (cls), and the server's first answer (ttfb). Only for
	// the page that was loaded, not for moves within an app.
	//
	// off      not measured: opened in the background, or not begun.
	// loading  the largest part may still appear.
	// left     the page was left once. What appears now no longer says how fast it
	//          loaded; only reactions and jumps still count.
	let timing = 'off'
	let loaded, speedSent, hiddenAt = Infinity
	const speed = {}, nav = () => performance.getEntriesByType('navigation')[0] || {}, shown = () => nav().activationStart || 0
	const watch = () => {
		if (omit.includes('speed') || real('hidden')) return // Loaded in the background, at no particular speed.
		// A script that came late asks whether the page was hidden before; only
		// Chrome and its kin remember. A page loaded ahead is hidden until shown.
		for (const e of performance.getEntriesByType('visibility-state'))
			if (e.name === 'hidden' && (e.startTime > shown() || !shown())) hiddenAt = Math.min(hiddenAt, e.startTime)
		if (hiddenAt <= 0) return
		const on = (type, fn, options) => {
			try {
				const o = new PerformanceObserver(list => list.getEntries().forEach(fn))
				o.observe({type, buffered: true, ...options})
				readers.push(() => o.takeRecords().forEach(fn))
			} catch {} // This browser cannot measure it.
		}
		timing = 'loading'
		// Safari keeps no record of hidden time. A largest part that appears more
		// than a minute after the load came when the reader first showed a tab
		// opened in the background.
		const late = e => nav().loadEventEnd > 0 && e.startTime > nav().loadEventEnd + 60000
		on('largest-contentful-paint', e => { if (timing === 'loading' && e.startTime < hiddenAt && !late(e)) speed.lcp = Math.max(0, e.startTime - shown()) })
		// Jumps within a second of each other, for five seconds at most, count as one.
		let sum = 0, first = 0, last = 0
		on('layout-shift', e => {
			if (e.hadRecentInput) return
			if (e.startTime - last > 1000 || e.startTime - first > 5000) { sum = 0; first = e.startTime }
			last = e.startTime
			sum += e.value
			speed.cls = Math.max(speed.cls || 0, sum)
		})
		// One slow reaction in fifty is left out, as Google does.
		const slow = new Map()
		const react = e => {
			if (!e.interactionId) return
			slow.set(e.interactionId, Math.max(slow.get(e.interactionId) || 0, e.duration))
			speed.inp = [...slow.values()].sort((a, b) => b - a)[Math.floor(slow.size / 50)]
		}
		on('event', react, {durationThreshold: 40})
		on('first-input', react)
		if (PerformanceObserver.supportedEntryTypes?.includes('layout-shift')) speed.cls = speed.cls || 0
		const begun = nav().responseStart
		if (begun > 0) speed.ttfb = Math.max(0, begun - shown())
	}
	const readers = []
	const sendSpeed = () => {
		if (timing === 'off' || !loaded) return // Nor for a page that is not counted.
		readers.forEach(read => read())
		const end = nav().loadEventEnd // 0 until then.
		if (timing === 'loading' && end > 0 && end < hiddenAt) speed.load = Math.max(0, end - shown())
		timing = 'left'
		const now = JSON.stringify(speed)
		if (now === speedSent || now === '{}') return
		speedSent = now
		send({k: 'speed', ...speed, v: loaded})
	}

	// Sent each time the page is hidden; the server keeps the highest values.
	const flush = () => {
		sendSpeed()
		if (!view || !reading) return
		const d = Math.round(seconds), now = d + ' ' + scroll
		if (now === sent) return
		sent = now
		send({k: 'engage', d, y: scroll})
	}

	const start = ref => {
		const q = new URLSearchParams(location.search)
		const id = Array.from(crypto.getRandomValues(new Uint8Array(12)), b => b.toString(16).padStart(2, '0')).join('')
		if (here() !== address) { // Not when the browser brought the same page back.
			address = here()
			page = pageName()
		}
		const counted = custom()
		state = counted ? 'reading' : 'skipped'
		view = counted ? id : ''
		seconds = scroll = 0
		sent = ''
		lastInput = lastTick = Date.now()
		if (counted) send({k: 'view', p: page, t: title, f: fields, r: ref, w: innerWidth,
			us: q.get('utm_source') || q.get('ref') || '', uc: q.get('utm_campaign') || ''})
	}

	// Single-page apps: a new address is a new view. Wait a moment for the new title,
	// and for redirects: a path that was only passed through is not a view.
	const move = () => {
		if ((state === 'reading' || state === 'skipped') && here() !== address) {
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
		if (here() !== address) return start('')
		state = view ? 'reading' : 'skipped' // Straight back to where we were: the same view goes on.
		lastTick = Date.now()
	}
	for (const name of ['pushState', 'replaceState']) {
		const original = history[name]
		// An extension may have locked it. Then moves within an app are not seen, but the page is.
		try {
			history[name] = function () {
				measure()
				const result = original.apply(this, arguments)
				move()
				return result
			}
		} catch {}
	}
	addEventListener('popstate', move)

	// gocounter('signup', 'footer'), or
	// <button data-gocounter-event="signup" data-gocounter-detail="footer">.
	window.gocounter = (name, detail) => {
		if (!view || !name) return
		const same = here() === address
		send({k: 'event', n: String(name), x: String(detail ?? ''), p: same ? page : here(), t: same ? title : real('title'), f: same ? fields : given, w: innerWidth})
	}
	listen('click', e => {
		const el = near(e.target, '[data-gocounter-event]')
		if (el) window.gocounter(say(el, 'data-gocounter-event'), say(el, 'data-gocounter-detail'))
		else follow(e)
	}, true)

	// data-track="links,downloads,forms" counts these by themselves. Addresses are
	// sent without their parameters, and of a form only its name, never what is in it.
	const track = (script.dataset.track || '').split(',').map(t => t.trim())
	const file = /\.(pdf|epub|mobi|zip|gz|tar|tgz|7z|rar|dmg|exe|msi|pkg|deb|rpm|apk|csv|xlsx?|docx?|pptx?|key|txt|md|json|xml|mp3|m4a|wav|mp4|mov|iso|ics)$/i
	const follow = e => {
		const a = near(e.target, 'a[href]')
		let u
		try { u = new URL(a.href) } catch { return }
		if (!/^https?:$/.test(u.protocol)) return // Not mail addresses and phone numbers.
		const away = u.hostname !== location.hostname
		const address = (away ? u.hostname : '') + u.pathname
		if (file.test(u.pathname) && track.includes('downloads')) window.gocounter('Download', address)
		else if (away && track.includes('links')) window.gocounter('Outbound link', address)
	}
	// The middle button opens a link in a new tab.
	listen('auxclick', e => { if (e.button === 1) follow(e) }, true)
	if (track.includes('forms')) listen('submit', e => {
		const f = e.target
		if (f instanceof Element && !near(f, '[data-gocounter-event]'))
			window.gocounter('Form', say(f, 'name') || say(f, 'id') || page)
	}, true)

	// data-wait="person" counts the view only at the first sign of a person, so a
	// page that nobody touches sends nothing. Until then no timer runs; only the
	// browser's speed records are watched, which it keeps anyway.
	const person = ['pointerdown', 'pointermove', 'keydown', 'touchstart', 'wheel', 'scroll']
	const begin = () => {
		// Where an extension or a setting took the speed records away, the view still counts.
		try { watch() } catch { timing = 'off' }
		if (script.dataset.wait !== 'person') return count()
		const first = () => {
			person.forEach(type => removeEventListener(type, first, true))
			count()
		}
		person.forEach(type => addEventListener(type, first, {passive: true, capture: true}))
	}
	const count = () => {
		start(real('referrer'))
		loaded = view
		if (reading) {
			for (const type of ['scroll', 'pointermove', 'pointerdown', 'keydown'])
				addEventListener(type, () => { lastInput = Date.now() }, {passive: true, capture: true})
			setInterval(measure, 1000)
		}
		const leave = () => {
			settle() // This may be the last chance to count a page just opened.
			flush()
		}
		listen('visibilitychange', () => {
			if (real('hidden')) leave()
			else lastInput = lastTick = Date.now()
		})
		addEventListener('pagehide', leave)
		// The browser brought the page back from its back/forward cache.
		addEventListener('pageshow', e => { if (e.persisted) start('') })
	}
	if (real('prerendering')) listen('prerenderingchange', begin, {once: true})
	else begin()
	})
})()
