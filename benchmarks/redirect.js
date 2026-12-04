import http from "k6/http";
import { check } from "k6";
import { SharedArray } from "k6/data";
import exec from "k6/execution";

const codes = new SharedArray("codes", () =>
    JSON.parse(open("./codes.json"))
);

const mode = __ENV.MODE || "hit";
const baseURL = __ENV.BASE_URL || "http://localhost:8090";

export const options = {
    maxRedirects: 0,

    scenarios: {
        redirects: {
            executor: "constant-arrival-rate",
            rate: 20,
            timeUnit: "1s",
            duration: __ENV.DURATION || "60s",
            preAllocatedVUs: 10,
            maxVUs: 50,
        },
    },

    summaryTrendStats: ["avg", "med", "p(95)", "max"],

    thresholds: {
        checks: ["rate==1"],
        http_req_failed: ["rate==0"],
        dropped_iterations: ["count==0"],
    },
};

export default function () {
    // Hit/baseline tests reuse one code.
    // Miss tests use each code only once.
    const index = mode === "miss"
        ? exec.scenario.iterationInTest
        : 0;

    if (index >= codes.length) {
        exec.test.abort("Not enough unique codes for the miss test");
        return;
    }

    const response = http.get(`${baseURL}/${codes[index]}`, {
        tags: { name: "GET /:code" },
    });

    check(response, {
        "returns 302": (res) => res.status === 302,
        "has redirect destination": (res) => Boolean(res.headers.Location),
    });
}