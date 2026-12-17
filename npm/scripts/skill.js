// Writes the specsync skill into one agent skill directory, following the
// same rule as `specsync install-skill` (cmd/specsync/installskill.go):
// SKILL.md is recorded in .specsync-skill.sha256 beside it ("<hex>  SKILL.md"
// plus "# specsync <version>"). A file that no longer matches its record was
// edited and is kept; a symlinked skill directory or SKILL.md is user-managed
// and kept; a copy recorded by a newer specsync is not downgraded.
const crypto = require("crypto");
const fs = require("fs");
const path = require("path");

const RECORD_NAME = ".specsync-skill.sha256";

function sha256(content) {
  return crypto.createHash("sha256").update(content).digest("hex");
}

// True when a is newer than b, comparing dot-separated numeric parts (same
// rule as versionCompare in cmd/specsync/autoupdate.go).
function versionNewer(a, b) {
  if (!a || !b || a === b) return false;
  const pa = a.trim().split(".");
  const pb = b.trim().split(".");
  for (let i = 0; i < Math.min(pa.length, pb.length); i++) {
    const x = parseInt(pa[i], 10) || 0;
    const y = parseInt(pb[i], 10) || 0;
    if (x !== y) return x > y;
  }
  return pa.length > pb.length;
}

function isSymlink(p) {
  try {
    return fs.lstatSync(p).isSymbolicLink();
  } catch {
    return false;
  }
}

function readRecord(recordPath) {
  let text;
  try {
    text = fs.readFileSync(recordPath, "utf8");
  } catch {
    return null;
  }
  const lines = text.split("\n");
  const hash = ((lines[0] || "").trim().split(/\s+/)[0] || "").toLowerCase();
  const m = lines.slice(1).map((l) => l.trim().match(/^# specsync (\S+)$/)).find(Boolean);
  return { hash, version: m ? m[1] : "" };
}

// Write to a temp file in the same directory, then rename over the target.
function writeAtomic(dest, content) {
  const tmp = path.join(path.dirname(dest), `.${path.basename(dest)}.tmp-${process.pid}-${crypto.randomBytes(4).toString("hex")}`);
  try {
    fs.writeFileSync(tmp, content, { mode: 0o644 });
    fs.renameSync(tmp, dest);
  } catch (e) {
    try {
      fs.unlinkSync(tmp);
    } catch {}
    throw e;
  }
}

// Returns one of:
//   "installed"            SKILL.md and its record were written
//   "installed-unrecorded" SKILL.md was written, the record was not
//   "kept-symlink"         the directory or SKILL.md is a symlink
//   "kept-edited"          SKILL.md no longer matches its record
//   "kept-newer"           a newer specsync recorded the installed copy
// Hooks lets tests simulate a failed record write.
function installSkillTo(dir, skill, version, hooks = {}) {
  const dest = path.join(dir, "SKILL.md");
  const recordPath = path.join(dir, RECORD_NAME);
  if (isSymlink(dir) || isSymlink(dest)) return "kept-symlink";

  if (fs.existsSync(dest)) {
    const current = fs.readFileSync(dest);
    const record = readRecord(recordPath);
    if (record && record.hash && !current.equals(skill)) {
      if (record.hash !== sha256(current)) return "kept-edited";
      if (versionNewer(record.version, version)) return "kept-newer";
    }
  }

  fs.mkdirSync(dir, { recursive: true });
  // Drop the old record first: an interrupted write then leaves an
  // unrecorded file, never new text under an old record (read as edited).
  try {
    fs.unlinkSync(recordPath);
  } catch (e) {
    if (e.code !== "ENOENT") throw e;
  }
  writeAtomic(dest, skill);
  try {
    (hooks.writeRecord || writeAtomic)(recordPath, `${sha256(skill)}  SKILL.md\n# specsync ${version}\n`);
  } catch {
    return "installed-unrecorded";
  }
  return "installed";
}

module.exports = { RECORD_NAME, installSkillTo, sha256, versionNewer };
