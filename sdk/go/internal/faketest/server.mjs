import { control } from "virtax/testing";
const fake = await control({ address: "127.0.0.1", port: Number(process.env.PORT), dial: false });
console.log("listening");
process.on("SIGTERM", async () => { await fake.close(); process.exit(0); });
