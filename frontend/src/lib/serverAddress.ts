/**
 * @file serverAddress.ts
 * @description What an admin is told about the server address (HARBOUR_PUBLIC_URL, or the household's own): nothing when it is the origin this browser uses, else one sentence saying that none is set or that it differs. Invitation links, sitter links and device setups start with that address, so a wrong one sends people to a place they cannot reach.
 * Used by: features/settings/ServerAddressNotice.
 */

/** The origin of an address ("https://home.example.org"), or null when it is not an http or https URL. */
function originOf(address: string): string | null {
  try {
    const url = new URL(address);
    return url.protocol === 'http:' || url.protocol === 'https:' ? url.origin : null;
  } catch {
    return null;
  }
}

/** The sentence for an admin, or null when the server address is the origin of this page. */
export function serverAddressProblem(publicUrl: string, pageOrigin: string): string | null {
  if (publicUrl === '') {
    return `No server address is set, so invitation links and device setups use the address of the browser that makes them (here ${pageOrigin}). Set HARBOUR_PUBLIC_URL on the server to the address everyone uses.`;
  }
  const origin = originOf(publicUrl);
  if (origin === null) {
    return `The server address “${publicUrl}” is not a web address, so links built from it do not work. Set HARBOUR_PUBLIC_URL on the server to an address such as https://home.example.org.`;
  }
  if (origin === originOf(pageOrigin)) return null;
  return `This browser uses ${pageOrigin}, but the server address is ${origin}: invitation links and device setups point there. If that is not the address everyone uses, change HARBOUR_PUBLIC_URL on the server.`;
}
