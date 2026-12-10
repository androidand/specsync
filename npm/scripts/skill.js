// Writes the specsync skill into one agent skill directory, following the
// same rule as `specsync install-skill` (cmd/specsync/installskill.go):
// SKILL.md is recorded in .specsync-skill.sha256 beside it, and a file that
// no longer matches its record was edited and is kept.
const crypto = require("crypto");
const fs = require("fs");
const path = require("path");

const RECORD_NAME = ".specsync-skill.sha256";

function sha256(content) {
  return crypto.createHash("sha256").update(content).digest("hex");
}

// Returns "kept" when an edited SKILL.md was left alone, else "installed".
function installSkillTo(dir, skill) {
  const dest = path.join(dir, "SKILL.md");
  const recordPath = path.join(dir, RECORD_NAME);
  if (fs.existsSync(dest) && fs.existsSync(recordPath)) {
    const recorded = (fs.readFileSync(recordPath, "utf8").trim().split(/\s+/)[0] || "").toLowerCase();
    const current = fs.readFileSync(dest);
    if (recorded && recorded !== sha256(current) && !current.equals(skill)) {
      return "kept";
    }
  }
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(dest, skill);
  fs.writeFileSync(recordPath, `${sha256(skill)}  SKILL.md\n`);
  return "installed";
}

module.exports = { RECORD_NAME, installSkillTo, sha256 };
