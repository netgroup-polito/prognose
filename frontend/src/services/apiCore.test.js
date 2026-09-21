import { readErrorBody } from './apiCore';

const respondWith = (body, { status = 500, statusText = 'Internal Server Error', contentType } = {}) =>
  new Response(body, { status, statusText, headers: contentType ? { 'Content-Type': contentType } : {} });

describe('readErrorBody', () => {
  it('keeps a JSON error body as it is', async () => {
    const details = await readErrorBody(
      respondWith(JSON.stringify({ message: 'Resource is already booked' }), { status: 409, contentType: 'application/json' })
    );

    expect(details).toEqual({ message: 'Resource is already booked' });
  });

  it('uses a plain text body as the message', async () => {
    const details = await readErrorBody(respondWith('SSH key not valid', { status: 400, contentType: 'text/plain' }));

    expect(details).toEqual({ message: 'SSH key not valid' });
  });

  it('replaces an HTML error page with the message for the status', async () => {
    const details = await readErrorBody(
      respondWith('<!DOCTYPE html><html><body><h1>Oops!</h1></body></html>', { contentType: 'text/html' })
    );

    expect(details).toEqual({ message: 'Internal server error. Please contact the administrator.' });
  });

  it('recognises an HTML page even when it is served without a content type', async () => {
    const details = await readErrorBody(respondWith('  <html><body>Bad gateway</body></html>', { status: 502 }));

    expect(details).toEqual({ message: 'Bad gateway. Please try again later.' });
  });

  it('falls back to the status when the body is empty', async () => {
    const details = await readErrorBody(respondWith('', { status: 418, statusText: "I'm a teapot" }));

    expect(details).toEqual({ message: "Error 418: I'm a teapot" });
  });
});
