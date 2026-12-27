import type { Row } from "./stats"

// Google's limit for a good Largest Contentful Paint, in milliseconds.
export const goodLCP = 2500

// With fewer measured views, one slow visitor decides where a page stands.
export const enoughViews = 10

export const slowestPages = (pages: Row[]) =>
  pages
    .filter((r) => r.lcp! > goodLCP && (r.lcpViews ?? 0) >= enoughViews)
    .sort((a, b) => b.lcp! - a.lcp!)
    .slice(0, 4)
