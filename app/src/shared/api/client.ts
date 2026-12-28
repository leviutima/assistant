import { config } from '../config';
import { session } from '../session';
import { Assistant } from './assistant';

export const assistant = new Assistant({
  url: config.assistantUrl,
  fetch: (url, init) => fetch(url, init),
  tokens: session,
});
