import http from 'k6/http';
import { check, fail, sleep } from 'k6';

const BASE_URL = __ENV.BASE_URL;
const ADMIN_PASSWORD = __ENV.ADMIN_PASSWORD;
const VUS = Number(__ENV.VUS || 300);

export const options = {
  stages: [
    { duration: __ENV.RAMP_UP || '2m', target: VUS },
    { duration: __ENV.STEADY || '5m', target: VUS },
    { duration: __ENV.RAMP_DOWN || '2m', target: 0 },
  ],
  summaryTrendStats: ['avg', 'min', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
  thresholds: {
    http_req_failed: ['rate<0.01'], 
  },
};

const JSON_HEADERS = { 'Content-Type': 'application/json' };

export function setup() {
  if (!BASE_URL || !ADMIN_PASSWORD) {
    fail('BASE_URL and ADMIN_PASSWORD must be set');
  }
  const login = http.post(`${BASE_URL}/login`,
    JSON.stringify({ username: 'admin', password: ADMIN_PASSWORD }),
    { headers: JSON_HEADERS });
  if (login.status !== 200) {
    fail(`login failed: ${login.status} ${login.body}`);
  }
  const token = login.json('token');

  const playlist = http.post(`${BASE_URL}/playlists`,
    JSON.stringify({ name: `loadtest-${Date.now()}` }),
    { headers: { ...JSON_HEADERS, Authorization: `Bearer ${token}` } });
  if (playlist.status !== 201) {
    fail(`cannot create playlist: ${playlist.status} ${playlist.body}`);
  }
  return { token, playlistId: playlist.json('id') };
}

export default function (data) {
  const headers = { ...JSON_HEADERS, Authorization: `Bearer ${data.token}` };
  const get = (path, name) => {
    const res = http.get(`${BASE_URL}${path}`, { headers, tags: { name } });
    check(res, { [`${name} 200`]: (r) => r.status === 200 });
  };

  const created = http.post(`${BASE_URL}/tracks`, JSON.stringify({
    title: `track-${__VU}-${__ITER}`,
    artist: 'k6',
    duration_sec: 180,
    playlist_id: data.playlistId,
  }), { headers, tags: { name: 'POST /tracks' } });
  check(created, { 'POST /tracks 201': (r) => r.status === 201 });
  if (created.status !== 201) {
    sleep(1);
    return;
  }
  const trackId = created.json('id');

  get('/tracks', 'GET /tracks');
  get(`/tracks/${trackId}`, 'GET /tracks/{id}');
  get('/playlists', 'GET /playlists');
  get('/tracks', 'GET /tracks');
  get(`/playlists/${data.playlistId}/tracks`, 'GET /playlists/{id}/tracks');
  get(`/tracks/${trackId}`, 'GET /tracks/{id}');
  get('/tracks', 'GET /tracks');
  get('/playlists', 'GET /playlists');
  get(`/playlists/${data.playlistId}/tracks`, 'GET /playlists/{id}/tracks');

  sleep(1); 
}
