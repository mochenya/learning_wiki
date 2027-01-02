import { execFileSync, spawn, type ChildProcess } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { createInterface } from 'node:readline';
import type { Readable } from 'node:stream';

/** 已编译的 learningwiki 单二进制绝对路径。 */
export const LEARNINGWIKI_BINARY = resolve(
  import.meta.dirname,
  '../../bin',
  process.platform === 'win32' ? 'learningwiki.exe' : 'learningwiki',
);

/** 临时隔离运行环境句柄。 */
export interface IsolatedEnv {
  home: string;
  env: Record<string, string>;
  cleanup: () => Promise<void>;
}

/** 启动后的测试服务句柄。 */
export interface RunningServer {
  process: ChildProcess;
  matched: string;
  stop: () => Promise<void>;
}

/** 启动 learningwiki 子进程的参数。 */
export interface StartServerOptions {
  args: readonly string[];
  env: Record<string, string>;
  stream: 'stdout' | 'stderr';
  match: RegExp;
  errorMessage: string;
}

/**
 * 创建临时隔离目录与跨平台环境变量，避免测试进程继承个人库配置或凭据。
 */
export async function createIsolatedEnv(
  prefix: string,
  extraEnv?: Record<string, string>,
): Promise<IsolatedEnv> {
  const home = await mkdtemp(join(tmpdir(), prefix));
  const env: Record<string, string> = {
    HOME: home,
    USERPROFILE: home,
    AppData: home,
    XDG_CONFIG_HOME: join(home, 'config'),
    XDG_DATA_HOME: join(home, 'data'),
    XDG_STATE_HOME: join(home, 'state'),
    ...extraEnv,
  };
  return {
    home,
    env,
    cleanup: () => rm(home, { recursive: true, force: true }),
  };
}

/**
 * 在隔离环境中同步执行一次 learningwiki CLI 命令（如初始化或导入测试数据）。
 */
export function runCLI(args: readonly string[], env: Record<string, string>): void {
  execFileSync(LEARNINGWIKI_BINARY, args, { env });
}

/**
 * 从子进程输出流匹配首个满足条件的行；匹配后立即关闭 readline 并恢复流持续排空，
 * 避免后续日志写满 64KB 操作系统管道缓冲区导致子进程阻塞。
 */
export async function waitForFirstMatch(
  stream: Readable,
  pattern: RegExp,
  errorMessage: string,
): Promise<string> {
  const lines = createInterface({ input: stream });
  try {
    for await (const line of lines) {
      const matched = line.match(pattern)?.[0];
      if (matched) {
        return matched;
      }
    }
  } finally {
    lines.close();
    stream.on('error', () => {});
    stream.resume();
  }
  throw new Error(errorMessage);
}

/**
 * 启动 learningwiki 服务子进程并等待关键启动输出，返回匹配内容与安全停止回调。
 */
export async function startLearningWikiServer(options: StartServerOptions): Promise<RunningServer> {
  const child = spawn(LEARNINGWIKI_BINARY, options.args, {
    env: options.env,
    stdio:
      options.stream === 'stdout' ? ['ignore', 'pipe', 'inherit'] : ['ignore', 'ignore', 'pipe'],
  });

  let spawnError: Error | null = null;
  const closed = new Promise<void>((resolveClose) => {
    child.once('error', (err) => {
      spawnError = err;
      resolveClose();
    });
    child.once('close', () => {
      resolveClose();
    });
  });

  const stop = async () => {
    if (child.pid !== undefined && child.exitCode === null && child.signalCode === null) {
      child.kill();
    }
    await closed;
  };

  const targetStream = options.stream === 'stdout' ? child.stdout : child.stderr;
  if (!targetStream) {
    await stop();
    throw new Error(`无法读取子进程 ${options.stream} 输出流`);
  }

  try {
    const matched = await waitForFirstMatch(targetStream, options.match, options.errorMessage);
    return { process: child, matched, stop };
  } catch (err) {
    await stop();
    if (spawnError) {
      throw spawnError;
    }
    throw err;
  }
}
