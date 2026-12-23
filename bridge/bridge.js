/*
*======================================================================================================*
#                                                                                                      #
#                                                   ++***#                                             #
#  /usr/bin/                                    **#%%#**#                                              #
#                                            *#%@@@@@%%%@@                                             #
#                                           #%%%%       %%%%%                                          #
#             +*****++++*                 .==%%%%#       ##%%#       %@@@@@%#                          #
#        *##%@@@@%##******* %%%@%%       #====####***      ***      %@@@@@@%#*#                        #
#      *#@@@@@@@%%%####%% :#%%%%%%%%#          #*****     :*++     %%%%%%%%%%##                        #
#     *%@@@@@       : ####    : ######  :        **++     :+++     ::::::######     :                  #
#  ##%%@@@@%%%%     ::#****%%  :#####**   #       +++     ++*             *****     : %                #
#   %%@%%%%#####*    ::#****% :#*****#+*  ***     ++++++++++****         :*+++        %%               #
#       ##*******     : ****   +++*#% ** :***     +++++  : *++++%@@@#     *+++        ###              #
#          *+++++*    :++++## +++*#   +++++++  : +++++    @%*+*@@@@@%##*   +++       : ####            #
#            ++++    : +++*#  +++#    +++++++  ::*+++*    @@    @@%#####*  *++#       :* **+*          #
#           :*+++   : +++##  :++*#     +++++     @%##       #    #######  : @@@       :  :    #*       #
#           :*+++++++**     :+++* *++++          *%@   :#        @####**  : @@@@          :   *+*      #
#          :#++++***      +++++++*++++++         *###   ##    :#*#*#*      #%%%###          @@@@%#     #
#        ::#++++       : ++ +++++   ++++  :## :: ########**   :***    :**### : ####        @@@@@%#@    #
#       :: %+++#        ::++ ++++   +++   :###  #*********     **         ::   : *####    #%%%#####@.  #
#       ::  @@@           ::: @@@@         #### :********     :*#                ##############****    #
#       : @@@                :@@@@@       ######                #                 *###***********      #
#       :%#%%    :%           #%%%%### #########                                : *************        #
#       : ###    :##         : #################  *                            ::***********           #
#     : : #########*        ::**##***************                              ::**                    #
#     :%##**********      ::**  *************** ****                                                   #
#     : ***********       ::     :: *******`     ***                                                   #
#        *********                                                                                     #
#            #                                                                                         #
# ---------------------------------------------------------------------------------------------------- #
#                                                                                                      #
#          _   __      _ __           _____ __               __      ____       _     __               #
#         / # / /___  (_) /_____ _   / ___// /_  ____  _____/ /__   / __ )_____(_)___/ /___ ____       #
#        /  #/ / __ \/ / __/ __ `/   \__ \/ __ \/ __ \/ ___/ //_/  / __  / ___/ / __  / __ `/ _ \      #
#       / /#  / /_/ / / /_/ /_/ /   ___/ / / / / /_/ / /__/ ,<    / /_/ / /  / / /_/ / /_/ /  __/      #
#      /_/ #_/\____/_/\__/\__,_/   /____/_/ /_/\____/\___/_/#_#  /_____/_/  /_/\__,_/\__, /\___/       #
#                                                                                   /____/             #
#                                                                                                      #
# ---------------------------------------------------------------------------------------------------- #
#                                                                                                      #
#   Discord:   perlx3                                                                                  #
#   Email:     perl@make1t.com                                                                         #
#   Github:    github.com/atmega168                                                                    #
#                                                                                                      #
+======================================================================================================+
*/


import fs from 'node:fs';
import fsp from 'node:fs/promises';
import yargs from 'yargs';
import { hideBin } from 'yargs/helpers';
import path from 'node:path';
import { exit } from 'node:process';
import console from 'node:console';
import { execFile } from 'node:child_process';


/* How often we trigger the polling loop - Reads the flags written by the noita mod */
const INTERVAL_MS = 50;

/* Windows Appdata LocalLow is where we are saving our config */
const PATH_LOCALLOW = path.join(process.env.USERPROFILE, "appdata", "LocalLow");
const PATH_FLAGS_DEFAULT = path.join(PATH_LOCALLOW, "Nolla_Games_Noita", "save00", "persistent", "flags");
const PATH_CONF_DEFAULT = path.join(PATH_LOCALLOW, "NoitaShockBridge", "config.json");

/* Just some Regex Helpers to do config Sanitaton / Checking */
const PIAPI_REGEX = /^[abcdef0-9]{8}-(?:[abcdef0-9]{4}-){3}[abcdef0-9]{12}$/i;
const OPENURL_REGEX = /^(?:http[s]?:\/\/).+/i; // lazy
const OPENAPI_REGEX = /^(?:[A-Z0-9+\/]{4}){15}(?:[A-Z0-9+\/]{4}|[A-Z0-9+\/]{3}=|[A-Z0-9+\/]{2}={2})$/i // 48 byte base64 token - will it always be 48 bytes? IDK

/* HTTP Client Settings - Our UserAgent and Timeouts */
const USER_AGENT = 'NoidShockBridge v0.11.1 Beta';
const TIMEOUT_MS = 5000;

/* The minimum legth and max length of a command we will send via the api 
   Though we do use a trick for shorter Times on openshock where
   we send a command before the other finishes - this replaces the current action */

const OPENSHOCK_MIN_LENGTH = 300;
const MAX_LENGTH = 15000;

/* Serial Settings - OpenShock and PiShock hubs talk at 115200, if a hub is missing or unplugged we retry it */
const SERIAL_BAUD = 115200;
const SERIAL_RETRY_MS = 5000;
const OPENSHOCK_MODELS = ['caixianlin', 'petrainer', 'petrainer998dr', 'wellturnt330', 'd80'];


const SHOCK_CMD = {
  openshock: { shock: 'Shock', vibrate: 'Vibrate', beep: 'Sound', stop: 'Stop' },
  pishock: { shock: 0, vibrate: 1, beep: 2 },
  openshock_serial: { shock: 'shock', vibrate: 'vibrate', beep: 'sound', stop: 'stop' },
  pishock_serial: { shock: 'shock', vibrate: 'vibrate', beep: 'beep', stop: 'end' }
}


/* Kind of a messey config but it works for now. This is a Default / Example config
   which is created on first start-up if a config does not exist */
  
const CONFIG_DEFAULT = {
  'flag_dir': PATH_FLAGS_DEFAULT,
  'flag_dir_comment': "Path to your noita save directory flag directory",
  'fire_shock': {
    'enabled': true,
    '_comment': 'Enables shock patern while on fire, default 5% shock and 100 vibrate alternting, fire-shock level sets the fire shock level while fire-shock is enabled',
    'level': 5
  },
  'death_shock': {
    'enabled': true,
    '_comment': 'Enables death shock pattern, 4 short shocks of random percentage between range below, followed by 1 second long maxlevel bellow shock',
    'maxlevel': 60,
    'minlevel': 10,
  },
  'damage_shock': {
    'enabled': true,
    '_comment': 'Get shocked - Based on damage done, shock log scaled vs your total HP',
    'maxlevel': 75,
    'minlevel': 5
  },
  'pishock':
  {
    'api_key': "Pi-Shock-Api-Key-23Du-293k-etc",
    '_comment': " you can use share_codes and or shocker_ids",
    'share_codes': [
      '0882S3HP99',
      'S27VR77828',
    ],
    'shocker_ids': [
      '39483',
      '23672'
    ]
  },
  'openshock':
  {
    'api_url': "https://api.openshock.app/",
    'api_key': "ThisIsYouOpenShockAPIKEyItIsVeryLongWithNoDashesOrSpaces",
    'shocker_ids': [
      '39829383',
      '32938490'
    ]
  },
  'pishock_serial':
  {
    'enabled': false,
    '_comment': "PiShock hub over USB, Requires V3 firmware. I do not recomend you put the same shocker ID in serial as api.",
    'port': "COM3",
    'shocker_ids': [
      39483,
      23672
    ]
  },
  'openshock_serial':
  {
    'enabled': false,
    '_comment': "OpenShock hub over USB. id is the RF ID of the shocker (0-65535), not the long openshock API id. model is caixianlin, petrainer, petrainer998dr, wellturnt330 or d80",
    'port': "COM4",
    'shockers': [
      { 'model': "caixianlin", 'id': 12345 }
    ]
  }
};

const argv = yargs(hideBin(process.argv))
  .option('c', {
    alias: 'config',
    type: 'string',
    description: 'Config File Path',
    default: PATH_CONF_DEFAULT,
    defaultDescription: "%USERPROFILE%\\AppData\\LocalLow\\NoitaShockBridge\\config.json",
  })
  .option('f', {
    alias: 'flag-dir',
    type: 'string',
    description: 'Noita Save Flag Directory Path',
    default: "",
  })
  .option('d', {
    alias: 'debug',
    type: 'boolean',
    default: false,
    description: 'Log request and pattern timing',
  })
  .help()
  .alias('h', 'help')
  .strict()
  .parse();


  


// When we check the config we will flag true if we have shockers
var FLAG_DO_PISHOCK = false;
var FLAG_DO_OPENSHOCK = false;
var FLAG_DO_PISHOCK_SERIAL = false;
var FLAG_DO_OPENSHOCK_SERIAL = false;




/**
 *  Debug timing
 */

const T0 = performance.now();
const now = () => performance.now() - T0;          // ms since program start
const fmt = ms => ms.toFixed(1).padStart(9);
const since = t0 => `+${(now() - t0).toFixed(1)}ms`;
let cmdSeq = 0;



/* Helpers */

class Watchdog {

    constructor(timemout) {
        this._lastWatchdogAt = Date.now();
        this._timeOutMS = Number(timemout);
    }

    get lastWatchdog() {
        return this._lastWatchdogAt;
    }

    isBarking() {
      return (Date.now() - this._lastWatchdogAt ) >= this._timeOutMS;
    }

    feed() {
      this._lastWatchdogAt = Date.now();
    }
}

function checkShockValue(shock) {
  if (typeof shock !== 'number' || shock < 0 || shock > 100) {
    console.error("Invalid Shock Value, Must be 0-100 " + shock);
    return false;
  }
  return true;
}

function checkMinMax(minshock, maxshock) {
  if (checkShockValue(minshock) && checkShockValue(maxshock)) {
    if (!(minshock <= maxshock)) {
      console.error("Min Shock Value " + minshock + " not less than or equal to Max Shock Value " + maxshock);
      return false;
    }
    return true;
  }
  return false;
}

function dbg(tag, msg){ if (argv.debug) console.log(`${fmt(now())} ${tag} ${msg}`)};

const clamp = (n, lo, hi) => Math.min(hi, Math.max(lo, n));


const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));
const sleepUntil = t => sleep(Math.max(0, t - now()));
const isTimeOut = (started, maxtime) => (Date.now() - started) >= maxtime;

// The Higher the curve number - the more intense at lower values.

function damageToIntensity(damage, totalHP, min = 5, max = 100, curve = 10) {
  if (damage <= 0 || totalHP <= 0) return 0; // That Aint Right
  const fraction = Math.min(damage / totalHP, 1);          // 0..1, capped at 100%
  const scaled = Math.log1p(curve * fraction) / Math.log1p(curve);
  return Math.round(min + (max - min) * scaled);
}



// Checks the enabled and port options of a serial section
function checkSerialConf(name, cfg) {
  if (typeof cfg.enabled !== 'boolean') {
    console.error(name + ".enabled must be either true or false");
    return false;
  }
  if (typeof cfg.port !== 'string' || !/^COM\d+$/i.test(cfg.port)) {
    console.error(name + ".port must be a COM port, like COM3");
    return false;
  }
  return true;
}

const isIdInRange = (id, max) => /^\d+$/.test(String(id)) && Number(id) <= max;


/* Load & Parse Config - Its ugly but it works fine */

function loadConf(confPath = PATH_CONF_DEFAULT) {
  if (!fs.existsSync(confPath)) {
    if (confPath == PATH_CONF_DEFAULT) {
      fs.mkdirSync(path.dirname(confPath), { recursive: true });
      fs.writeFileSync(confPath, JSON.stringify(CONFIG_DEFAULT, null, 2) + '\n');
      console.log("Created default config at " + confPath + ". Please updated it and run again.");
    } else {
      console.error("Could not open config file at " + confPath);
    }
    exit(1);
  }

  var ourConfig = {};
  var configBad = false;

  try {
    ourConfig = JSON.parse(fs.readFileSync(confPath, 'utf8'));
  } catch (err) {
    console.error(`Could not read config ${confPath}: ${err.message}`);
    exit(1);
  }

  // Valid Noita Save Flag Dir?
  if (ourConfig.flag_dir) {
    let isDir = false;
    try { isDir = fs.statSync(ourConfig.flag_dir).isDirectory(); } catch { }
    if (!isDir) {
      console.log("flag_dir is not a valid directory we can open: " + ourConfig.flag_dir);
      configBad = true;
    }
  } else {
    console.log("flag_dir is a required config option.");
    configBad = true;
  }

  // check fire_shock settings
  if (ourConfig.fire_shock) {
    if (ourConfig.fire_shock.enabled) {
      if (typeof ourConfig.fire_shock.enabled !== 'boolean') {
        console.log("fire_shock.enabled must be either true or false");
        configBad = true;
      } else {
        if (ourConfig.fire_shock.level != null) {
          if (!checkShockValue(ourConfig.fire_shock.level)) {
            configBad = true;
          }
        } else {
          ourConfig.fire_shock.level = 5;
        }
      }
    } else {
      ourConfig.fire_shock.enabled = false;
      ourConfig.fire_shock.level = 0;
    }
  }

  // Check Death Shock
  if (ourConfig.death_shock) {
    if (ourConfig.death_shock.enabled) {
      if (typeof ourConfig.death_shock.enabled !== 'boolean') {
        console.log("death_shock.enabled must be either true or false");
        configBad = true;
      } else {
        if (ourConfig.death_shock.minlevel != null || ourConfig.death_shock.maxlevel != null) {
          if (!checkMinMax(ourConfig.death_shock.minlevel, ourConfig.death_shock.maxlevel)) {
            configBad = true;
          }
        } else {
          ourConfig.death_shock.minlevel = 10;
          ourConfig.death_shock.maxlevel = 60;
        }
      }
    } else {
      ourConfig.death_shock.enabled = false;
      ourConfig.death_shock.minlevel = 0;
      ourConfig.death_shock.maxlevel = 0;
    }
  }

  // check Damage Shock
  if (ourConfig.damage_shock) {
    if (ourConfig.damage_shock.enabled) {
      if (typeof ourConfig.damage_shock.enabled !== 'boolean') {
        console.log("damage_shock.enabled must be either true or false");
        configBad = true;
      } else {
        if (ourConfig.damage_shock.minlevel || ourConfig.damage_shock.maxlevel) {
          if (!checkMinMax(ourConfig.damage_shock.minlevel, ourConfig.damage_shock.maxlevel)) {
            configBad = true;
          }
        } else {
          ourConfig.damage_shock.minlevel = 5;
          ourConfig.damage_shock.maxlevel = 60;
        }
      }
    } else {
      ourConfig.damage_shock.enabled = false;
      ourConfig.damage_shock.minlevel = 0;
      ourConfig.damage_shock.maxlevel = 0;
    }
  }

  // Check Pishock Conf
  if (ourConfig.pishock && typeof ourConfig.pishock === 'object') {
    if (ourConfig.pishock.api_key && typeof ourConfig.pishock.api_key === 'string') {
      if (!ourConfig.pishock.api_key.match(PIAPI_REGEX)) {
        console.log("This pishock API key looks invalid - or their api changed again, idk - check it");
        configBad = true;
      } else {
        let share_codes_len = 0;
        let shocker_ids_len = 0;
        if (Array.isArray(ourConfig.pishock.share_codes)) {
          share_codes_len = ourConfig.pishock.share_codes.length;
        }
        if (Array.isArray(ourConfig.pishock.shocker_ids)) {
          shocker_ids_len = ourConfig.pishock.shocker_ids.length;
        }
        if (share_codes_len > 0 || shocker_ids_len > 0) {
          FLAG_DO_PISHOCK = true;
        }
        if (share_codes_len == 0) delete ourConfig.pishock.share_codes;
        if (shocker_ids_len == 0) delete ourConfig.pishock.shocker_ids;
      }
    }
  }

  // Check OpenShock Conf
  if (ourConfig.openshock && typeof ourConfig.openshock === 'object') {
    if (ourConfig.openshock.api_url && typeof ourConfig.openshock.api_url === 'string') {
      if (ourConfig.openshock.api_url.match(OPENURL_REGEX)) {
        ourConfig.openshock.api_url = ourConfig.openshock.api_url.endsWith('/') ? ourConfig.openshock.api_url : ourConfig.openshock.api_url + '/';
      } else {
        console.log("OpenShock API URI Not a avallid http or https URL");
        configBad = true;
      }
    } else {
      ourConfig.openshock.api_url = "https://api.openshock.app/";
    }
    if (ourConfig.openshock.api_key && typeof ourConfig.openshock.api_key === 'string') {
      if (!ourConfig.openshock.api_key.match(OPENAPI_REGEX)) {
        console.log("OpenShock API Key Looks Wrong - Double Check");
        configBad = true;
      } else {
        if (Array.isArray(ourConfig.openshock.shocker_ids)) {
          if (ourConfig.openshock.shocker_ids.length > 0) {
            FLAG_DO_OPENSHOCK = true;
          }
        }
      }
    }
  }

  // Check PiShock Serial Conf
  if (ourConfig.pishock_serial?.enabled) {
    const ids = ourConfig.pishock_serial.shocker_ids;
    if (!checkSerialConf('pishock_serial', ourConfig.pishock_serial)) {
      configBad = true;
    } else if (!Array.isArray(ids) || ids.length == 0 || !ids.every(id => isIdInRange(id, 0xFFFFFFFF))) {
      console.log("pishock_serial.shocker_ids must be a list of shocker id numbers");
      configBad = true;
    } else {
      ourConfig.pishock_serial.shocker_ids = ids.map(Number);
      FLAG_DO_PISHOCK_SERIAL = true;
    }
  }

  // Check OpenShock Serial Conf
  if (ourConfig.openshock_serial?.enabled) {
    const shockers = ourConfig.openshock_serial.shockers;
    if (!checkSerialConf('openshock_serial', ourConfig.openshock_serial)) {
      configBad = true;
    } else if (!Array.isArray(shockers) || shockers.length == 0 ||
      !shockers.every(s => OPENSHOCK_MODELS.includes(s?.model) && isIdInRange(s.id, 65535))) {
      console.log("openshock_serial.shockers needs a model (" + OPENSHOCK_MODELS.join(", ") + ") and an id (0-65535) for each shocker");
      configBad = true;
    } else {
      ourConfig.openshock_serial.shockers = shockers.map(s => ({ model: s.model, id: Number(s.id) }));
      FLAG_DO_OPENSHOCK_SERIAL = true;
    }
  }

  if (!FLAG_DO_PISHOCK && !FLAG_DO_OPENSHOCK && !FLAG_DO_PISHOCK_SERIAL && !FLAG_DO_OPENSHOCK_SERIAL) {
    console.log("No PiShock or OpenShock devices configured - nothing to send to.");
    configBad = true;
  }
  if (configBad) {
    console.log("Your config had some issues, please correct issues above and try again.");
    exit(1);
  }
  return ourConfig;
}


/* Pishock API */

async function piShockDoV2(method, id, op, intensity, duration, tag = '') {
  const t = `${tag}[pishock ${id}]`;
  const t0 = now();
  dbg(t, 'send');
  const res = await fetch(`https://api.pishock.com/Shockers/${method}/${id}`, {
    method: 'POST',
    headers: PISHOCK_HEADERS,
    body: JSON.stringify({
      "AgentName": USER_AGENT,
      "Operation": op,
      "Duration": duration,
      "Intensity": intensity,
      "MinimumDuration": 0,
      "MinimumIntensity": 0,
      "IntensityAsPercentage": true
    }),
    signal: AbortSignal.timeout(TIMEOUT_MS),
  });
  dbg(t, `headers ${since(t0)} HTTP ${res.status}`);

  const text = (await res.text()).trim();
  dbg(t, `body    ${since(t0)} ${text}`);
  if (!argv.debug) console.log(text);
  if (!res.ok) {
    throw new Error(`PiShock ${method} ${id}: HTTP ${res.status} "${text}"`);
  }
  return { provider: 'pishock', method: method, id: id, ok: true, ms: now() - t0 };
}

async function sendPiShock(config, { action, intensity, duration }, tag = '') {
  if (action === 'stop') return []; // no stop on pishock
  const toShock = [
    ...(config.shocker_ids ?? []).map(id => ({ 'method': 'OperateById', 'id': id })),
    ...(config.share_codes ?? []).map(id => ({ 'method': 'OperateByShare', 'id': id }))
  ];

  const results = await Promise.allSettled(
    toShock.map(act => piShockDoV2(act.method, act.id, SHOCK_CMD.pishock[action], intensity, duration, tag))
  );
  return results.map((r, i) =>
    r.status === 'fulfilled'
      ? r.value
      : { provider: 'pishock', method: toShock[i].method, id: toShock[i].id, ok: false, error: r.reason.message }
  );
}


/* OpenShock API */

let openshock_action_queue = 0;

function mk_openshock_body(ids, type, intensity, duration) {
  return JSON.stringify({
    customName: USER_AGENT,
    shocks: ids.map(id => ({ id, type, intensity, duration, exclusive: true })),
  });
}

async function openshock_post(cfg, body, tag = '') {
  const t = `${tag}[openshock]`;
  const t0 = now();
  dbg(t, 'send');
  const res = await fetch(`${cfg.api_url}2/shockers/control`, {
    method: 'POST',
    headers: OPENSHOCK_HEADERS,
    body,
    signal: AbortSignal.timeout(TIMEOUT_MS),
  });
  dbg(t, `headers ${since(t0)} HTTP ${res.status}`);
  const text = await res.text();
  dbg(t, `body    ${since(t0)}`);
  if (!res.ok) throw new Error(`OpenShock HTTP ${res.status}: ${text}`);
}

async function sendOpenShock(cfg, { action, intensity, duration }, tag = '') {
  const ids = cfg.shocker_ids ?? [];
  if (ids.length <= 0) return [];

  const myActionQueue = ++openshock_action_queue;
  const type = SHOCK_CMD.openshock[action];
  // we can do shorter shocks if we send a second action or stop action after
  const isShort = action !== 'stop' && duration < OPENSHOCK_MIN_LENGTH;
  const startedAt = now();

  await openshock_post(cfg, mk_openshock_body(ids, type, intensity, clamp(duration, OPENSHOCK_MIN_LENGTH, 30000)), tag);

  if (isShort) {
    // How much time is left until we should stop?
    const remaining = Math.max(0, duration - (now() - startedAt));
    const due = now() + remaining;
    dbg(`${tag}[openshock stop]`, `scheduled in ${remaining.toFixed(1)}ms`);

    setTimeout(async () => {
      dbg(`${tag}[openshock stop]`, `timer fired, late by ${(now() - due).toFixed(1)}ms`);
      if (myActionQueue !== openshock_action_queue) {
        dbg(`${tag}[openshock stop]`, 'skipped, newer action sent');
        return; // a different action was sent anyway
      }
      try {
        await openshock_post(cfg, mk_openshock_body(ids, SHOCK_CMD.openshock.stop, 0, OPENSHOCK_MIN_LENGTH), `${tag}[stop]`);
      } catch (err) {
        console.error('OpenShock sub 300 ms stop failed - haha ooops, sorry:', err.message);
      }
    }, remaining);
  }
  return ids.map(id => ({ provider: 'openshock', target: id, ok: true }));
}


/* Serial */

// Current open ports by config section name, only in here while they are usable
const serial_ports = {};

async function openSerial(name, port, isRetry = false) {
  try {
    // Use Windows mode(m) command to setup the port
    // DTR and RTS off so opening the port does not reboot the hub, flow control off so writes do not wait on it
    await new Promise((resolve, reject) => execFile('mode.com',
      [`${port}:`, `BAUD=${SERIAL_BAUD}`, 'PARITY=n', 'DATA=8', 'STOP=1', 'xon=off', 'odsr=off', 'octs=off', 'idsr=off', 'dtr=off', 'rts=off'],
      { windowsHide: true },
      err => err ? reject(new Error('port not found or in use by another program')) : resolve()));
    serial_ports[name] = await fsp.open('\\\\.\\' + port, 'r+');
    console.log(`[${name}] ${port} open`);
  } catch (err) {
    if (!isRetry) console.error(`[${name}] could not open ${port}: ${err.message} - will keep trying`);
    setTimeout(openSerial, SERIAL_RETRY_MS, name, port, true);
  }
}

// 
async function serial_write(name, cfg, targets, lines, tag = '') {
  const t = `${tag}[${name}]`;
  const t0 = now();
  const handle = serial_ports[name];
  let error;
  if (!handle) {
    error = 'serial port not open';
  } else {
    try {
      dbg(t, `send ${lines.join(' ')}`);
      await handle.write(lines.join('\n') + '\n');
      dbg(t, `written ${since(t0)}`);
    } catch (err) {
      error = err.message;
      /* If the serial port is still in our dictionary then it is safe for use to 
       remove it and try to reopen it - otherwise another task did already */
      if (serial_ports[name] === handle) {
        delete serial_ports[name];
        handle.close().catch(() => { });
        setTimeout(openSerial, SERIAL_RETRY_MS, name, cfg.port);
      }
    }
  }
  return targets.map(target => ({ provider: name, target, ok: !error, error }));
}

function sendPiShockSerial(cfg, { action, intensity, duration }, tag = '') {
  const op = SHOCK_CMD.pishock_serial[action];
  const lines = cfg.shocker_ids.map(id => {
    const value = { id, op, duration: action === 'stop' ? 0 : duration };
    if (action === 'shock' || action === 'vibrate') value.intensity = intensity;
    return JSON.stringify({ cmd: 'operate', value });
  });
  return serial_write('pishock_serial', cfg, cfg.shocker_ids, lines, tag);
}

/* Same trick as the api - for anything under 300 ms, send the minimum and then a stop
   I checked the firmware and there are 300ms minimum referances still. 
   however I dont remember how serial out of range is handled or if it applies. 
   But I am pretty sure it did so using the smae trick just in case */

let openshock_serial_action_queue = 0;

function mk_openshock_serial_lines(shockers, type, intensity, durationMs) {
  return shockers.map(({ model, id }) =>
    'rftransmit ' + JSON.stringify({ model, id, type, intensity, durationMs }));
}

async function sendOpenShockSerial(cfg, { action, intensity, duration }, tag = '') {
  const ids = cfg.shockers.map(s => s.id);
  const myActionQueue = ++openshock_serial_action_queue;
  const type = SHOCK_CMD.openshock_serial[action];

  if (action !== 'stop' && duration < OPENSHOCK_MIN_LENGTH) {
    setTimeout(async () => {
      if (myActionQueue !== openshock_serial_action_queue) return; // a newer action already replaced this one
      const stop = mk_openshock_serial_lines(cfg.shockers, SHOCK_CMD.openshock_serial.stop, 0, OPENSHOCK_MIN_LENGTH);
      const results = await serial_write('openshock_serial', cfg, ids, stop, `${tag}[stop]`);
      if (!results[0].ok) console.error('OpenShock serial stop failed:', results[0].error);
    }, duration);
  }

  const lines = mk_openshock_serial_lines(cfg.shockers, type, intensity, Math.max(duration, OPENSHOCK_MIN_LENGTH));
  return serial_write('openshock_serial', cfg, ids, lines, tag);
}


/* Control */

 /* 
    We do not want to wait for command replies from APIS - 
    We instead launch asynchronis tasks and catch errors and log them. 
    So create the tasks and return right away so we can queue 
    actions for all devices & apis
*/
function sendCommand(action, intensity, duration) {
  _sendCommand(action, intensity, duration)
    .catch(err => console.error(`${action} failed:`, err.message));
}

/ * Here we actuall take the generic command and send it to configured devices */

async function _sendCommand(action, intensity, duration) {

  if (!['shock', 'vibrate', 'beep', 'stop'].includes(action)) {
    throw new Error(`Unknown action: ${action}`);
  }
  if (duration <= 0) {
    throw new Error(`Why even send a command? 0ms`);
  }

  const cmd = {
    action,
    intensity: clamp(Math.round(Number(intensity) || 0), 0, 100),
    duration: clamp(Math.round(Number(duration) || 100), 100, MAX_LENGTH),
  };

  // Debug Tracing and Timing
  const tag = `#${++cmdSeq} ${action}`;
  const t0 = now();
  if (argv.debug) {
    dbg(tag, `queued intensity=${cmd.intensity} dur=${cmd.duration}`);
  } else {
    console.log(`Sending ${action} at ${intensity} for ${duration}`);
  }


  let tasks = [];

  // Queue Tasks - asynchronis 
  if (FLAG_DO_PISHOCK) {
    tasks.push(sendPiShock(config.pishock, cmd, tag));
  }
  if (FLAG_DO_OPENSHOCK) {
    tasks.push(sendOpenShock(config.openshock, cmd, tag));
  }
  if (FLAG_DO_PISHOCK_SERIAL) {
    tasks.push(sendPiShockSerial(config.pishock_serial, cmd, tag));
  }
  if (FLAG_DO_OPENSHOCK_SERIAL) {
    tasks.push(sendOpenShockSerial(config.openshock_serial, cmd, tag));
  }

  // Wait for all Tasks to finish 
  const results = (await Promise.all(tasks)).flat();

  // Log the results
  dbg(tag, `all done ${since(t0)}`);
  for (const r of results) {
    if (!r.ok) console.error(`[${r.provider}] ${r.method ?? ""} ${r.target ?? r.id} failed: ${r.error}`);
  }
  return results;
}

// Handlers all setup - Now to start loading Config and Setup Main Loop

// Load Config - Will exit here on config failure
const config = loadConf(argv.config);

// Did the user Specify where to look for noita save flags on the cmdline? Priortize That.
const FLAGS_DIR = argv.f || config.flag_dir;

// Client Headers for Openshock HTTP API Request
const OPENSHOCK_HEADERS = {
  'OpenShockToken': config.openshock?.api_key,
  'User-Agent': USER_AGENT,
  'Content-Type': 'application/json'
}
// Client headers for PiShock HTTP API Requests (BTW pishock API is... special)
const PISHOCK_HEADERS = {
  'X-PiShock-Api-Key': config.pishock?.api_key,
  'User-Agent': USER_AGENT,
  'Content-Type': 'application/json'
}

/* If we have serial comms enabled open them */
if (FLAG_DO_PISHOCK_SERIAL) openSerial('pishock_serial', config.pishock_serial.port);
if (FLAG_DO_OPENSHOCK_SERIAL) openSerial('openshock_serial', config.openshock_serial.port);

/*  Main Loop Setup! Let's Go! */

// Flags seen last poll
let previous = new Set();

// This flag is set when in a main poll task - if true, on is still running
let busy = false;

// First Poll loop we want to set a baseline of what flags are set
// we dont want to accidentally shock based on flags not cleaned up 
let initialized = false;

// Are we doing the deathloop shock pattern?
let deathLoopRunning = false;

// What about the fire loop?
let fireLoopRunning = false;
const FIRE_MAX_MS = 120000; // safety: never loop longer than 2 minutes

// This is our watchdog - This is compared with the last seqence number on 
// watchdog events and updated - to ensure game loop is running
let lastWatchdog = "";
// 2 Second Watchdog
const wd = new Watchdog(2000);

// Game State Related Info  
let onFire = false;
let isPaused = false;
let ourTotalHP = 0;
// We - well i should say I am not using this for shock calculations
// but it is here so you can do what you like
let ourCurrentHP = 0;

async function doDeathOuch(minOuch, maxOuch, finalBlowHP) {
  const totalHP = ourTotalHP;
  if (!config.death_shock.enabled || deathLoopRunning) return; // No Shocky Enabled or running
  if (maxOuch == 0 || finalBlowHP <= 0) return; // why even?
  deathLoopRunning = true;
  const baseowie = damageToIntensity(finalBlowHP, totalHP, minOuch, maxOuch, 35);
  try {
    let next = now();
    for (let i = 0; i < 4; i++) {
      const jitter = 0.15;
      const owie = clamp(Math.round(baseowie + (Math.random() * 2 - 1) * jitter * (maxOuch - minOuch)), minOuch, maxOuch);
      dbg('[death]', `step ${i} late by ${(now() - next).toFixed(1)}ms`);
      sendCommand('shock', owie, 120);
      next += 300; // 120 on + 180 off
      await sleepUntil(next);
      if (wd.isBarking()) break;
    }
    dbg('[death]', `final late by ${(now() - next).toFixed(1)}ms`);
    sendCommand('shock', maxOuch, 600);
  } catch (err) {
    console.error('Death pattern failed: ', err.message);
  } finally {
    deathLoopRunning = false;
  }
}


async function doFireOuch(level) {
  if (!config.fire_shock.enabled || fireLoopRunning) return; // only one loop at time
  fireLoopRunning = true;
  let started = Date.now();
  try {
    let next = now();
    while (onFire && !isTimeOut(started, FIRE_MAX_MS) && !wd.isBarking()) {
      while (isPaused) {
        await sleep(50);
        started += 50;
        next = now();
      }
      dbg('[fire]', `shock late by ${(now() - next).toFixed(1)}ms`);
      sendCommand('shock', level, 150);
      next += 150;
      await sleepUntil(next);
      if (!onFire || isTimeOut(started, FIRE_MAX_MS) || wd.isBarking()) break;
      dbg('[fire]', `vibrate late by ${(now() - next).toFixed(1)}ms`);
      sendCommand('vibrate', 100, 200);
      next += 200;
      await sleepUntil(next);
    }
  } catch (err) {
    console.error('Fire pattern failed: ', err.message);
  } finally {
    fireLoopRunning = false;
  }
}

async function doOuchOuch(minOuch, maxOuch, OwieHP) {
  if (!config.damage_shock.enabled) return; // No Shocky Enabled
  const totalHP = ourTotalHP;
  // Percent Based Hurty - Please no Divide by zero
  if (totalHP > 0 && OwieHP > 0) {
    const ouchIntensity = damageToIntensity(OwieHP, totalHP, minOuch, maxOuch, 13);
    sendCommand('shock', ouchIntensity, 320);
  }
}

let lastPollAt = 0;
async function poll() {
  if (busy) {
    dbg('[poll]', 'skipped, previous poll still running');
    return;
  }
  busy = true;
  const pt = now();
  if (lastPollAt && pt - lastPollAt > INTERVAL_MS * 2) {
    dbg('[poll]', `gap ${(pt - lastPollAt).toFixed(1)}ms since last poll`);
  }
  lastPollAt = pt;

  try {
    const current = new Set(await fsp.readdir(FLAGS_DIR));
    if (!initialized) {
      previous = current;
      initialized = true;
      console.log(`baseline: ${current.size} existing flags ignored`);
      return;
    }

    for (const f of current) {
      if (f.startsWith("nsp_")) {
        if (!previous.has(f) || f.startsWith("nsp_health")) {
          const args = f.split("_");
          if (args.length < 2) continue;
          if (args[1] !== 'watchdog' && args[1] !== 'health') {
            dbg('[flag]', `${f} seen ${since(pt)} into poll`);
          }
          if (!argv.debug) console.log("CMD: ", args[1], "Values:", args.slice(2));
          switch (args[1]) {
            case "health": // nsp_health_CurrentHP_TotalHP - Health Info Update
              if (args.length >= 4) {
                ourCurrentHP = Number(args[2]);
                ourTotalHP = Number(args[3]);
              }
              break;
            case "damage": // nsp_damage_OuchDealt_isDead
              if (args.length >= 4) {
                let OwieHP = Number(args[2]);
                if (Number(args[3]) == 1 && config.death_shock.enabled) {
                  doDeathOuch(config.death_shock.minlevel, config.death_shock.maxlevel, OwieHP);
                } else {
                  doOuchOuch(config.damage_shock.minlevel, config.damage_shock.maxlevel, OwieHP);
                }
              }
              break;
            case "fire": // nsp_fire_(0|1)
              if (args.length >= 3) {
                let prev = onFire;
                onFire = (Number(args[2]) == 1);
                if (onFire != prev && onFire) {
                  doFireOuch(config.fire_shock.level);
                }
              }
              break;
            case "pause":
              if (args.length == 3) {
                isPaused = (Number(args[2]) == 1);
              }
              break;
            case "watchdog":
              if (args.length == 3) {
                const thisWatchDog = (Number(args[2]));
                // This is redundent as we check the flags before the loop - buuuut just to be safe
                if (thisWatchDog != lastWatchdog) {
                  lastWatchdog = thisWatchDog;
                  wd.feed();
                }
              }
              break;
          }
          await fsp.unlink(path.join(FLAGS_DIR, f)).catch(err => {
            if (err.code !== 'ENOENT') console.error(`Could not delete ${f}:`, err.message);
          });
          current.delete(f);
        }
      }
    }
    previous = current;
  } catch (err) {
    if (err.code !== 'ENOENT') console.error(err); // missing folder: just retry next tick
  } finally {
    if (now() - pt > INTERVAL_MS) dbg('[poll]', `slow ${since(pt)}`);
    busy = false;
  }
}


poll();
setInterval(poll, INTERVAL_MS);
/*
 ⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣠⣴⠶⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢠⣾⡿⠃⠀⠀⠀⠀⠀⢀⡀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣀⣘⣿⡧⠤⠤⠤⠖⠛⠋⠉⠙⢦⣀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣀⣤⡴⠚⠋⠉⠁⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢯⠙⠦⣄⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢀⣠⣤⡤⢤⣴⣞⣹⡿⠶⣶⠀⠀⠀⢰⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢸⠀⠀⠈⠛⢦⣀⣀⣴⠟⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢼⠁⢹⠁⣽⠏⠀⣠⣤⡴⠃⠀⠀⠀⣼⡀⠀⠀⠀⣠⠀⣤⣄⠀⠀⢸⠀⠀⠀⠀⠀⠓⢾⡁⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣀⣠⡴⣶⡶⣿⣇⠟⠀⠉⠀⢰⠏⠀⣤⣀⠀⠀⣸⠻⣷⠀⠀⣰⣿⣴⡯⠊⠀⢀⣿⣰⡄⠀⠶⢼⡄⠀⠙⡄⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⣠⡴⠛⣉⣠⣾⣿⡇⠞⠃⠀⠀⠀⠀⢾⡆⢰⣿⠁⢀⡼⠣⢤⣿⣤⠞⠁⢹⣯⣧⠀⠀⡼⠉⢿⣧⠀⠀⠀⢻⡄⠀⢹⡄⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⢀⣾⣋⣴⣶⣿⣿⣿⣿⡇⠀⠀⠀⠀⠀⠀⠘⣷⣾⣧⡴⠋⢀⡴⠚⠛⠛⢶⡦⣼⣿⣿⣀⡾⠁⠀⠘⣿⣆⠀⠀⠘⡇⠀⠀⢧⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠿⣿⣿⣿⣿⣿⣿⣿⣿⡇⠀⠀⠀⠀⠀⠀⠀⢹⣿⡃⠀⠀⠘⣆⠚⢉⡷⠀⢱⡄⠙⣿⡿⠁⢤⣤⣰⣿⣿⠃⠀⠀⣿⠀⠀⢸⡄⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠈⠙⠻⣿⣿⣿⣿⣿⡇⠀⠀⠀⠀⠀⠀⠀⣾⣿⡇⠀⠀⠀⠉⠙⢉⣥⠴⠚⠀⠀⠘⢧⠀⢸⢧⣼⣿⣿⡇⠀⠀⣾⠀⠀⢸⣽⣆⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠙⢿⣿⣿⡟⠀⠀⠀⠀⠀⠀⢀⣼⠏⣿⢧⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢻⣿⠿⢏⣿⡇⠀⣰⣯⣴⠀⢸⠀⠙⠧⠀⠀⠀⠀
⠀⠀⠀⠐⢤⡀⠀⠀⠀⠀⠀⠀⠘⢛⠟⠀⠀⠀⠀⠀⢀⣰⣿⠅⠀⠙⣿⠳⠤⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣺⠏⣇⣰⡟⣿⣿⣴⡟⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠉⠢⡀⠀⠀⠀⠀⡰⠋⠀⠀⠀⠀⠀⢀⣾⡿⠁⠀⠀⠀⠸⡆⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢀⣿⢀⣿⢏⣼⢯⣿⡟⠁⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠈⠳⣄⢀⡞⠁⠀⠀⠀⠀⠀⢀⣾⣿⣷⣠⠀⠀⠀⢸⡿⠀⠀⣖⠓⠒⠲⠤⠤⢄⣀⣀⠀⠀⠀⠀⢸⣿⠈⣿⡿⢡⣞⠋⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⣨⠏⠀⠀⠀⠀⠀⠀⢀⡞⣉⣈⢻⣿⣷⣤⣄⣼⡇⠀⠀⠙⠋⠉⠉⠉⠓⠒⠲⢭⣽⣲⣆⠀⣼⣿⠀⢿⡇⠀⠈⠓⢤⡀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⣰⠃⠀⠀⠀⠀⠀⠀⢀⡾⠋⠉⠉⠉⠛⢿⣿⣿⣿⡟⢶⣄⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢈⣩⡾⠟⠉⠀⢸⣷⡀⠀⠀⠀⠙⢦⡀⠀⠀⠀⠀⠀
⣆⡀⠀⠀⠀⠀⠀⣰⠃⠀⠀⠀⠀⠀⠀⢀⣾⠀⣀⡀⠀⠀⠀⠈⠻⣿⣿⡛⠲⢭⣗⠦⣤⣀⠀⣀⣠⣤⣴⣺⣿⣏⡀⡀⠀⢀⣴⣿⣷⡄⠀⡀⠀⠀⠙⢦⡀⠀⠀⠀
⠀⠙⠳⢄⡀⠀⢠⠇⠀⠀⠀⠀⠀⠀⠀⡼⠉⠉⠲⢯⠑⠆⠀⠀⠀⠙⣿⣷⡀⠀⠈⠉⠻⢿⣿⣝⡻⣿⣿⣷⣄⠙⠿⢷⡶⠟⠙⣇⡙⢮⣀⠘⠲⢄⡀⠀⠙⣆⠀⠀
⠀⠀⠀⠀⠙⠢⡾⠀⠀⠀⠀⠀⠀⠀⡼⠃⠀⠀⠀⠈⢳⠀⠀⠀⠀⠀⢹⣿⣇⢀⣠⠤⠚⣿⣿⣿⣿⣶⣭⣿⣿⣧⡀⠀⠀⠀⠀⠸⣽⡀⠈⠉⠛⠓⠒⠂⠀⠘⣧⠀
⠀⠀⠀⠀⠀⠀⡇⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⣿⠇⠀⠀⠀⠀⢸⣿⣿⣿⡅⠀⣼⡏⢻⣏⠻⣷⣍⡙⠛⣿⣿⡆⠀⠀⠀⠀⢻⡇⠀⠀⠀⠀⠀⠀⠀⠈⢸⡆
⠀⠀⠀⠀⡀⠒⠷⣀⡀⠀⠀⠀⠀⠀⠀⠀⠀⣀⣀⣴⣯⣸⠀⠀⠀⢀⣸⣿⣿⣿⢻⡴⣿⣅⣸⣿⡄⠈⠛⠿⣾⡿⣿⡿⣆⢀⠀⠀⠘⣿⠀⠀⠀⠀⠀⢀⣀⡴⠚⠁
⠀⠀⠀⠀⠙⠢⣄⡈⠉⠙⢷⡒⠒⠛⠻⣯⣭⣭⡿⢻⠟⠁⠀⠀⠠⣾⣿⣿⣿⣿⣄⡻⣬⣿⣿⣿⣦⣤⣤⣤⣤⣤⣘⣷⡘⣿⠀⠀⣴⡗⠒⠒⠒⠉⠉⠉⠁⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠙⢷⡀⠀⠙⠶⢤⣀⡀⠙⠦⣄⡀⠀⠀⣀⣀⣴⣿⣿⣿⣿⣿⣿⣷⣦⣦⣶⣿⣿⣿⣿⣿⣿⣿⣿⣿⣷⣿⣷⠾⠋⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠙⢦⣀⠀⠀⠀⠈⠙⠲⠤⣍⣉⠉⠀⠘⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⡿⣿⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⢀⣀⡂⠰⣄⠀⠀⠀⠲⢤⣀⡀⠉⠉⠒⢢⣨⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣧⢹⡇⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠉⠓⠬⠵⠤⠄⣀⣀⣘⣚⣶⠤⠒⠉⠀⠸⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣷⠈⢻⡀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠈⠉⠁⠀⠀⠀⠀⠀⠘⣷⢻⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⠀⠈⣧⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢹⡏⢻⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⠀⠀⠘⣇⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⠀⢀⠀⠀⠀⠤⠤⠤⠤⠤⠤⠤⠤⢀⣀⡠⢿⣮⢻⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⠀⠀⠀⠘⣆⠀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⠀⠀⠀⠀⠀⢀⠤⠖⠂⠉⠁⠀⠀⠀⠀⠀⠀⠀⠀⢀⣠⡴⠞⠉⠀⠘⣿⢃⣿⣿⣿⣿⣿⣿⣿⠟⢿⣿⣿⣿⣿⣿⣿⡇⠀⠀⠀⠹⡀⠀⠀⠀⠀⠀⠀⠀⠀
⠀⠀⠀⢀⣀⠄⠀⠀⢀⣀⣀⣀⣀⠠⠀⢀⣀⣀⣠⢴⠿⠟⠋⠀⠀⠀⠀⠀⠀⢹⡇⢹⣿⣿⣿⣿⣿⣿⣤⣾⣿⣿⣿⣿⣿⣿⣿⡀⠀⠀⠀⣧⠀⠀⠀⠀⠀⠀⠀⠀
 */
