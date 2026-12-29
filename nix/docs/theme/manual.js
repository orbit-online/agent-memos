const menu = document.querySelector('#menu')
const chapters = document.querySelector('#chapters')
function toggleMenu(open) {
  chapters.classList.toggle('open', open)
  menu.setAttribute('aria-expanded', String(open))
}
menu.onclick = () => toggleMenu(!chapters.classList.contains('open'))
const current = chapters.querySelector('[aria-current]')
if (current && current.offsetTop + current.offsetHeight > chapters.clientHeight) {
  chapters.scrollTop = current.offsetTop - chapters.clientHeight / 2
}

const root = document.documentElement
document.querySelector('#mode').onclick = () => {
  const dark = root.dataset.mode ? root.dataset.mode === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches
  root.dataset.mode = dark ? 'light' : 'dark'
  try { localStorage.setItem('memo-mode', root.dataset.mode) } catch {}
}

function wrap(node, className) {
  const box = document.createElement('div')
  box.className = className
  node.replaceWith(box)
  box.append(node)
  return box
}
for (const table of document.querySelectorAll('article table')) {
  wrap(table, 'table-scroll')
  for (const code of table.querySelectorAll('code')) {
    code.replaceChildren(...code.textContent.split(/(\s+)/).map(word => {
      if (!word.trim()) return word
      const span = document.createElement('span')
      span.textContent = word
      return span
    }))
  }
}
for (const pre of document.querySelectorAll('pre')) {
  const button = document.createElement('button')
  button.textContent = 'Copy'
  button.onclick = async () => {
    try {
      await navigator.clipboard.writeText(pre.textContent)
      button.textContent = 'Copied'
    } catch {
      const selection = getSelection()
      selection.selectAllChildren(pre)
      button.textContent = document.execCommand('copy') ? 'Copied' : 'Selected'
    }
    setTimeout(() => { button.textContent = 'Copy' }, 1600)
  }
  wrap(pre, 'sample').append(button)
}

const aside = document.querySelector('aside')
const localNav = aside.querySelector('nav')
if (localNav) {
  const sectionMenu = document.createElement('details')
  const summary = document.createElement('summary')
  summary.textContent = 'On this page'
  sectionMenu.append(summary, localNav.cloneNode(true))
  sectionMenu.querySelector('h2').remove()
  sectionMenu.className = 'section-menu'
  sectionMenu.addEventListener('click', event => {
    if (event.target.closest('a')) sectionMenu.open = false
  })
  document.querySelector('.crumb').after(sectionMenu)
}

const outline = [...document.querySelectorAll('aside nav a')].map(link => ({
  link, heading: document.getElementById(decodeURIComponent(link.hash.slice(1)))
})).filter(entry => entry.heading)
let active
function highlight() {
  const entry = outline.findLast(item => item.heading.getBoundingClientRect().top <= 130) || outline[0]
  if (!entry || entry === active) return
  active?.link.removeAttribute('aria-current')
  active = entry
  entry.link.setAttribute('aria-current', 'location')
  const offset = entry.link.offsetTop - aside.scrollTop
  if (offset < 0 || offset > aside.clientHeight - 40) {
    aside.scrollTop = entry.link.offsetTop - aside.clientHeight / 3
  }
}
addEventListener('scroll', highlight, { passive: true })
highlight()

const dialog = document.querySelector('dialog')
const input = dialog.querySelector('input')
const find = document.querySelector('#find')
const results = document.querySelector('#results')
const indexUrl = new URL(find.dataset.index, location.href)
let sections

function message(text) {
  const p = document.createElement('p')
  p.textContent = text
  results.replaceChildren(p)
}

async function openSearch() {
  toggleMenu(false)
  dialog.showModal()
  input.select()
  if (sections) return
  message('Loading search…')
  try {
    const response = await fetch(indexUrl)
    const { docs } = await response.json()
    const pages = new Map(docs.filter(d => !d.location.includes('#')).map(d => [d.location, d.title]))
    sections = docs.filter(d => d.location.includes('#')).map(d => ({
      ...d, page: pages.get(d.location.split('#')[0]), text: d.text.replaceAll('¶', '').trim()
    }))
    search()
  } catch {
    message('Could not load the search index. Close search and try again.')
  }
}

function search() {
  if (!sections) return
  const query = input.value.toLowerCase().trim()
  if (!query) return message('Search by command, topic or diagnostic.')
  const terms = query.split(/\s+/)
  const hits = []
  for (const section of sections) {
    const title = section.title.toLowerCase()
    const body = section.text.toLowerCase()
    if (!terms.every(term => title.includes(term) || body.includes(term))) continue
    const score = title === query ? 6 : title.includes(query) ? 5 :
      terms.every(term => title.includes(term)) ? 4 : body.includes(query) ? 3 : 1
    hits.push({ section, score })
  }
  if (!hits.length) return message('No matching sections.')
  results.replaceChildren()
  for (const { section } of hits.sort((a, b) => b.score - a.score).slice(0, 25)) {
    const a = document.createElement('a')
    a.href = new URL('../' + section.location, indexUrl)
    a.textContent = section.title
    const detail = document.createElement('span')
    const position = section.text.toLowerCase().indexOf(terms[0])
    const start = section.text.lastIndexOf(' ', Math.max(0, position - 36)) + 1
    const excerpt = section.text.slice(start, start + 110)
    detail.textContent = section.page + ' · ' + (start ? '…' : '') + excerpt + (section.text.length > start + 110 ? '…' : '')
    a.append(detail)
    a.onclick = () => dialog.close()
    results.append(a)
  }
  results.scrollTop = 0
}

input.oninput = search
find.onclick = openSearch
dialog.onclick = event => { if (event.target === dialog) dialog.close() }
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && chapters.classList.contains('open')) {
    toggleMenu(false)
    menu.focus()
  }
  if (event.key === '/' && !dialog.open && !event.ctrlKey && !event.altKey && !event.metaKey) {
    event.preventDefault()
    openSearch()
  }
  if (!dialog.open) return
  if (event.key === 'Enter' && event.target === input) {
    event.preventDefault()
    results.querySelector('a')?.click()
  }
  if (['ArrowDown', 'ArrowUp'].includes(event.key)) {
    event.preventDefault()
    const links = [input, ...results.querySelectorAll('a')]
    const step = event.key === 'ArrowDown' ? 1 : -1
    links[(links.indexOf(document.activeElement) + step + links.length) % links.length].focus()
  }
})
