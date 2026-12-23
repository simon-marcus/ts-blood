// A real stdio mapper. The tests run this from the resolved package directory.
const fs = require('node:fs');
const path = require('node:path');
const scenario = process.argv[2];
const projects = new Map();
const log = method => fs.appendFileSync('../../../calls', method + '\n');
log('spawn');
function send(id, result, error) {
    const body = Buffer.from(JSON.stringify({ jsonrpc: '2.0', id, result, error }));
    process.stdout.write('Content-Length: ' + body.length + '\r\n\r\n');
    process.stdout.write(body);
}
const pending = [];
function request({id, method, params: p}) {
    log(method);
    switch (method) {
        case 'initialize':
            if (scenario === 'invalid-init') return send(id, {positionEncoding: 42});
            if (scenario === 'reject' || scenario === 'dynamic-reject') return send(id, undefined, {code: -32000, message: 'refused'});
            if (scenario === 'debug') console.error('mapper ready');
            return send(id, {positionEncoding: scenario === 'encoding' ? 'utf-32' : scenario === 'utf16' ? 'utf-16' : 'utf-8',
                diagnosticSource: scenario === 'reserved' ? 'Ts' : 'widget'});
        case 'openProject': {
            if (scenario === 'project') return send(id, {watchedFiles: ['relative']});
            const dynamic = scenario === 'dynamic';
            const file = path.join(path.dirname(p.configFileName), 'mapper.txt');
            const value = dynamic ? fs.readFileSync(file, 'utf8') : '';
            projects.set(p.projectHandle, value);
            if (scenario === 'options') return send(id, {optionDiagnostics: [
                {path: ['rules', 0, 'name'], code: 98, messageText: 'Expected a string.'}]});
            return send(id, dynamic ? {configIdentity: value, watchedFiles: [file]} : {});
        }
        case 'closeProject':
            projects.delete(p.projectHandle);
            return send(id, null);
        case 'transform': {
            if (!projects.has(p.projectHandle)) throw new Error('Unknown handle');
            if (scenario === 'crash') process.exit(8);
            if (scenario === 'fail') return send(id, undefined, {code: 4, message: 'bad source'});
            const size = scenario === 'utf16' ? p.content.length : Buffer.byteLength(p.content);
            const result = {text: p.content, extension: '.ts', mappings: [[0, size, 0, size, 0]]};
            if (scenario === 'dynamic') {
                result.text = 'export const a = ' + projects.get(p.projectHandle) + ';';
                result.mappings = [];
            }
            if (scenario === 'diagnostic' || scenario === 'invalid-span') result.diagnostics = [{start: 0, length: scenario === 'diagnostic' ? 2 : 3, code: 99, messageText: 'Oops.'}];
            if (scenario === 'extension') result.extension = '.xyz';
            if (scenario === 'mapping') result.mappings = [[0, 1, 0, 1, 9]];
            if (scenario === 'directives') result.diagnosticDirectives = {directives: [[0, 1, 0, size, 0]]};
            if (scenario === 'supplemental') result.supplemental = [{text: 'export {};', extension: '.ts'}];
            if (scenario === 'concurrent') {
                pending.push([id, result]);
                if (pending.length === 2) while (pending.length) send(...pending.pop());
                return;
            }
            return send(id, result);
        }
    }
}
let input = Buffer.alloc(0);
process.stdin.on('data', chunk => {
    input = Buffer.concat([input, chunk]);
    while (true) {
        const split = input.indexOf('\r\n\r\n');
        if (split < 0) return;
        const size = Number(input.subarray(0, split).toString().split(':')[1]);
        if (input.length < split + 4 + size) return;
        const msg = JSON.parse(input.subarray(split + 4, split + 4 + size));
        input = input.subarray(split + 4 + size);
        request(msg);
    }
});
