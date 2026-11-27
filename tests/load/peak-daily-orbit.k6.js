import http from "k6/http";
import { check, sleep } from "k6";

// PlanetLogi Peak Daily Orbit (19:00-21:00) + Leaderboard Storm Load Test (P5-QA-02)
export const options = {
  scenarios: {
    peak_daily_orbit: {
      executor: "ramping-vus",
      startVUs: 50,
      stages: [
        { duration: "1m", target: 1000 },
        { duration: "3m", target: 5000 },
        { duration: "1m", target: 0 },
      ],
    },
  },
  thresholds: {
    http_req_duration: ["p(95)<250"],
    http_req_failed: ["rate<0.01"],
  },
};

const BASE_URL = __ENV.API_BASE_URL || "http://localhost:8080";

export default function () {
  const health = http.get(`${BASE_URL}/healthz`);
  check(health, { "healthz 200": (r) => r.status === 200 });

  const orbit = http.get(`${BASE_URL}/api/v1/daily-orbit/today?locale=id&grade=3`);
  check(orbit, { "daily orbit ok": (r) => r.status === 200 || r.status === 401 });

  const lb = http.get(`${BASE_URL}/api/v1/leaderboards/HERO_OF_DAY?scope=NATIONAL&viewMode=TOP50&locale=id`);
  check(lb, { "leaderboard <250ms": (r) => r.status === 200 && r.timings.duration < 250 });

  sleep(1);
}
