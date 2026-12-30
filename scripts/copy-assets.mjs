import { copyFile, cp, mkdir } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const root = fileURLToPath(new URL('../', import.meta.url));
const resolve = (...parts) => path.join(root, ...parts);

for (const dir of [
  'web/static/css',
  'web/static/js',
  'web/static/vendor/sweetalert2',
  'web/static/vendor/fontawesome/css',
]) {
  await mkdir(resolve(dir), { recursive: true });
}

for (const [source, destination] of [
  ['web/assets/js/app.js', 'web/static/js/app.js'],
  ['web/assets/js/fullscreen.js', 'web/static/js/fullscreen.js'],
  ['node_modules/sweetalert2/dist/sweetalert2.all.min.js', 'web/static/vendor/sweetalert2/sweetalert2.all.min.js'],
  ['node_modules/sweetalert2/LICENSE', 'web/static/vendor/sweetalert2/LICENSE'],
  ['node_modules/@fortawesome/fontawesome-free/css/all.min.css', 'web/static/vendor/fontawesome/css/all.min.css'],
  ['node_modules/@fortawesome/fontawesome-free/LICENSE.txt', 'web/static/vendor/fontawesome/LICENSE.txt'],
]) {
  await copyFile(resolve(source), resolve(destination));
}

await cp(
  resolve('node_modules/@fortawesome/fontawesome-free/webfonts'),
  resolve('web/static/vendor/fontawesome/webfonts'),
  { recursive: true },
);

console.log('Asset JavaScript, SweetAlert2, dan Font Awesome disalin ke web/static.');
