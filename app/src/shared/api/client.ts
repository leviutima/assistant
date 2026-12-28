import { fetch as fetchBytes } from 'expo/fetch';
import { config } from '../config';
import { session } from '../session';
import { Assistant } from './assistant';
import type { Fetch } from './http';

export const assistant = new Assistant({
  url: config.assistantUrl,
  fetch: (url, init) => fetch(url, init),
  fetchBytes: fetchBytes as unknown as Fetch,
  tokens: session,
});
