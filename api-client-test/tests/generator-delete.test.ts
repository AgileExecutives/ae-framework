import { execFile } from 'node:child_process';
import { copyFile, mkdir, mkdtemp, readFile, realpath, rm, symlink, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { describe, expect, it } from 'vitest';

const execFileAsync = promisify(execFile);
const clientRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const skeletonRoot = resolve(clientRoot, '../ae-cli/app-skeleton/api-client-<name>');

describe('generated DELETE methods', () => {
  it('preserves DELETE responses in both framework generators', async () => {
    const spec = {
      swagger: '2.0',
      info: { title: 'Generator test', version: '1.0' },
      paths: {
        '/widgets/{id}': {
          delete: {
            operationId: 'deleteWidget',
            parameters: [{ name: 'id', in: 'path', required: true, type: 'integer' }],
            responses: { '200': { description: 'Deleted' } },
          },
        },
        '/empty/{id}': {
          delete: {
            operationId: 'deleteEmpty',
            parameters: [{ name: 'id', in: 'path', required: true, type: 'integer' }],
            responses: { '204': { description: 'No content' } },
          },
        },
        '/booking/templates/by-user': {
          get: {
            operationId: 'listBookingTemplatesByUser',
            parameters: [{ name: 'page', in: 'query', type: 'integer' }],
            responses: { '200': { description: 'Templates' } },
          },
        },
      },
    };
    const server = createServer((_req, res) => {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify(spec));
    });
    await new Promise<void>(resolve => server.listen(0, '127.0.0.1', resolve));
    const address = server.address();
    if (!address || typeof address === 'string') throw new Error('Test server did not start');

    try {
      for (const root of [clientRoot, skeletonRoot]) {
        const temp = await realpath(await mkdtemp(join(tmpdir(), 'ae-api-generator-')));
        try {
          await mkdir(join(temp, 'scripts'));
          await writeFile(join(temp, 'package.json'), '{"type":"module"}');
          await symlink(join(clientRoot, 'node_modules'), join(temp, 'node_modules'));
          for (const script of ['generate-client.js', 'fix-generated-types.js']) {
            await copyFile(join(root, 'scripts', script), join(temp, 'scripts', script));
          }
          const env = {
            ...process.env,
            SWAGGER_URL: `http://127.0.0.1:${address.port}/swagger.json`,
            npm_config_offline: 'true',
          };
          await execFileAsync(process.execPath, [join(temp, 'scripts/generate-client.js')], { cwd: temp, env });
          await execFileAsync(process.execPath, [join(temp, 'scripts/fix-generated-types.js')], { cwd: temp, env });
          const client = await readFile(join(temp, 'src/client.ts'), 'utf8');

          expect(client).toContain("this.request<ApiResponse<any>>('DELETE', `/widgets/${id}`, undefined)");
          expect(client).toContain("this.request<ApiResponse<any> | '' | undefined>('DELETE', `/empty/${id}`, undefined)");
          expect(client).toContain('async deleteBookingTemplate(id: number)');
          expect(client).not.toContain('return response || { success: true }');
        } finally {
          await rm(temp, { recursive: true, force: true });
        }
      }
    } finally {
      await new Promise<void>((resolve, reject) => server.close(error => error ? reject(error) : resolve()));
    }
  }, 30000);
});
