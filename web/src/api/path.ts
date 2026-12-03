/**
 * withParams is a function that appends query parameters to an API path. Parameters that are null, undefined or empty
 * are left out, and every name and value is encoded so a value cannot alter the request.
 */
export function withParams(path: string, params: Record<string, string | null | undefined>): string {
  const query = Object.entries(params)
    .filter((entry): entry is [string, string] => entry[1] !== null && entry[1] !== undefined && entry[1] !== '')
    .map(([name, value]) => `${encodeURIComponent(name)}=${encodeURIComponent(value)}`)
    .join('&')

  return query ? `${path}?${query}` : path
}