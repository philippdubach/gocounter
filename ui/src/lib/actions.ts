export function exportSite(site: string) {
  location.assign("/api/export.csv?" + new URLSearchParams({ site }))
}
