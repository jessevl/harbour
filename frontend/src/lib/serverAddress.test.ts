/**
 * @file serverAddress.test.ts
 * @description Tests of the admin's server address sentence: none for the page's own origin, one for an unset, malformed or other address.
 */
import { describe, expect, it } from 'vitest';
import { serverAddressProblem } from './serverAddress';

describe('serverAddressProblem', () => {
  it('says nothing when the server address is this page’s origin', () => {
    expect(serverAddressProblem('https://home.example.org', 'https://home.example.org')).toBeNull();
    expect(serverAddressProblem('https://Home.Example.org:443/', 'https://home.example.org')).toBeNull();
    expect(serverAddressProblem('http://localhost:8070', 'http://localhost:8070')).toBeNull();
  });

  it('says when no address is set, naming the one in use', () => {
    expect(serverAddressProblem('', 'http://192.168.1.20:8070')).toMatch(/No server address is set.*192\.168\.1\.20:8070.*HARBOUR_PUBLIC_URL/);
  });

  it('says when the address is not a web address', () => {
    expect(serverAddressProblem('home.example.org', 'https://home.example.org')).toMatch(/not a web address/);
    expect(serverAddressProblem('ftp://home.example.org', 'https://home.example.org')).toMatch(/not a web address/);
  });

  it('says when this browser uses another address', () => {
    expect(serverAddressProblem('http://localhost:8070', 'https://home.example.org')).toMatch(/This browser uses https:\/\/home\.example\.org, but the server address is http:\/\/localhost:8070/);
    expect(serverAddressProblem('https://home.example.org', 'http://home.example.org')).toMatch(/but the server address is https:\/\/home\.example\.org/);
  });
});
