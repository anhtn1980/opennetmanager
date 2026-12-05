import { mountApp } from './app/mount';

const container = document.getElementById('root');
if (container === null) {
  throw new Error('missing #root element');
}

mountApp(container);
