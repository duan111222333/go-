"""
Python AI Diagnosis Service - 超声影像 AI 推理服务
通过 gRPC 与 Go 调度层通信，提供结节检测、胎心监测、影像分割等推理能力
"""
import diagnosis.proto_stub  # noqa: F401

import grpc
import time
import json
import logging
import os
import uuid
import threading
from concurrent import futures
from dataclasses import dataclass, field
from typing import Dict, List, Optional
from urllib import request as urllib_request
from urllib import error as urllib_error

import numpy as np

# gRPC 生成的代码（需通过 protoc 生成）
# 此处使用手动实现模拟 gRPC 接口
import ultrasound_pb2
import ultrasound_pb2_grpc

logging.basicConfig(level=logging.INFO, format='%(asctime)s [%(name)s] %(levelname)s: %(message)s')
logger = logging.getLogger("DiagnosisAgent")


@dataclass
class DiagnosisTask:
    task_id: str
    image_path: str
    model_type: str
    priority: int
    llm_provider: str = "NONE"
    status: str = "PENDING"
    result: Optional[dict] = None
    confidence: float = 0.0
    detections: List[dict] = field(default_factory=list)


class UltrasoundAIModel:
    """超声 AI 模型管理器 - 模拟 UNet 分割、ResNet 分类等模型"""

    def __init__(self):
        self.models = {}
        self._load_models()

    def _load_models(self):
        """加载 AI 模型（模拟）"""
        logger.info("Loading AI models...")
        # 实际项目中这里会加载 PyTorch/TensorFlow 模型
        # model = torch.load("models/unet_nodule.pth")
        self.models["NODULE_DETECTION"] = self._create_nodule_detector()
        self.models["FETAL_HEART"] = self._create_fetal_heart_monitor()
        self.models["SEGMENTATION"] = self._create_segmentation_model()
        logger.info(f"Loaded {len(self.models)} models")

    def _create_nodule_detector(self):
        """模拟结节检测模型（实际使用 ResNet / YOLO）"""
        def predict(image_data):
            # 模拟推理延迟
            time.sleep(1.5)
            # 模拟输出
            confidence = float(np.random.uniform(0.75, 0.98))
            detections = []
            num_detections = np.random.randint(0, 4)
            for i in range(num_detections):
                x_min = float(np.random.uniform(10, 200))
                y_min = float(np.random.uniform(10, 200))
                detections.append({
                    "x_min": x_min,
                    "y_min": y_min,
                    "x_max": x_min + float(np.random.uniform(20, 80)),
                    "y_max": y_min + float(np.random.uniform(20, 80)),
                    "label": "nodule",
                    "confidence": float(np.random.uniform(0.6, 0.95)),
                })
            max_det_conf = max([d["confidence"] for d in detections], default=0.0)
            risk_level = self._risk_from_confidence(confidence, max_det_conf)
            return {
                "confidence": confidence,
                "detections": detections,
                "extra": {
                    "risk_level": risk_level,
                    "priority_recommendation": "HIGH" if risk_level == "HIGH" else "NORMAL",
                    "size_mm": float(np.random.uniform(3, 25)),
                    "type": np.random.choice(["solid", "cystic", "mixed"]),
                    "echogenicity": np.random.choice(["hypoechoic", "hyperechoic", "isoechoic"]),
                    "quality_score": self._quality_score(image_data),
                    "explainability": {
                        "top_regions": len(detections),
                        "main_factor": "edge_and_texture",
                        "note": "Higher confidence suggests stronger lesion-like texture patterns.",
                    },
                }
            }
        return predict

    def _create_fetal_heart_monitor(self):
        """模拟胎心监测模型"""
        def predict(image_data):
            time.sleep(1.0)
            heart_rate = int(np.random.normal(140, 15))
            confidence = float(np.random.uniform(0.85, 0.99))
            risk_level = "LOW" if 110 <= heart_rate <= 160 else "MEDIUM"
            return {
                "confidence": confidence,
                "detections": [{
                    "x_min": 50.0, "y_min": 60.0, "x_max": 180.0, "y_max": 190.0,
                    "label": "fetal_heart", "confidence": confidence,
                }],
                "extra": {
                    "risk_level": risk_level,
                    "priority_recommendation": "HIGH" if heart_rate < 105 or heart_rate > 165 else "NORMAL",
                    "heart_rate_bpm": heart_rate,
                    "rhythm": "normal" if 110 <= heart_rate <= 160 else "abnormal",
                    "variability": float(np.random.uniform(5, 25)),
                    "quality_score": self._quality_score(image_data),
                    "explainability": {
                        "main_factor": "heartbeat_contour_consistency",
                        "note": "Rhythm confidence increases with stable contour periodicity.",
                    },
                }
            }
        return predict

    def _create_segmentation_model(self):
        """模拟图像分割模型（实际使用 UNet）"""
        def predict(image_data):
            time.sleep(2.0)
            confidence = float(np.random.uniform(0.88, 0.99))
            # 生成模拟分割掩码
            mask = np.random.randint(0, 2, (256, 256), dtype=np.uint8)
            area = float(np.sum(mask)) / (256 * 256) * 100  # 占比
            risk_level = "LOW" if area < 30 else ("MEDIUM" if area < 55 else "HIGH")
            return {
                "confidence": confidence,
                "detections": [],
                "extra": {
                    "risk_level": risk_level,
                    "priority_recommendation": "HIGH" if risk_level == "HIGH" else "NORMAL",
                    "mask_shape": [256, 256],
                    "area_percentage": round(area, 2),
                    "area_cm2": round(area * 0.15, 2),
                    "boundary_points": int(np.random.randint(50, 200)),
                    "quality_score": self._quality_score(image_data),
                    "explainability": {
                        "main_factor": "segmentation_area_distribution",
                        "note": "Large segmented area may indicate broader tissue involvement.",
                    },
                }
            }
        return predict

    @staticmethod
    def _quality_score(image_data: bytes) -> float:
        # 在无真实图像读取时，使用长度和扰动模拟质量评分。
        base = min(len(image_data) / 1024.0, 1.0)
        noise = float(np.random.uniform(0.65, 0.98))
        return round(max(base * 0.2 + noise * 0.8, 0.5), 3)

    @staticmethod
    def _risk_from_confidence(global_confidence: float, detection_confidence: float) -> str:
        score = (global_confidence * 0.6) + (detection_confidence * 0.4)
        if score >= 0.88:
            return "HIGH"
        if score >= 0.75:
            return "MEDIUM"
        return "LOW"

    def predict(self, model_type: str, image_data: bytes) -> dict:
        if model_type not in self.models:
            raise ValueError(f"Unknown model type: {model_type}")
        return self.models[model_type](image_data)


class DiagnosisServicer(ultrasound_pb2_grpc.DiagnosisServiceServicer):
    """gRPC 诊断服务实现"""

    def __init__(self):
        self.ai_model = UltrasoundAIModel()
        self.tasks: Dict[str, DiagnosisTask] = {}
        self.lock = threading.Lock()

    def SubmitDiagnosis(self, request, context):
        provider = self._normalize_provider(getattr(request, "llm_provider", ""))
        task = DiagnosisTask(
            task_id=request.task_id or str(uuid.uuid4()),
            image_path=request.image_path,
            model_type=request.model_type,
            priority=request.priority,
            llm_provider=provider,
        )

        if task.priority <= 0:
            task.priority = 5

        with self.lock:
            self.tasks[task.task_id] = task

        logger.info(f"Task submitted: {task.task_id} (model={task.model_type})")

        # 异步执行推理
        threading.Thread(target=self._run_inference, args=(task,), daemon=True).start()

        return ultrasound_pb2.DiagnosisResponse(
            task_id=task.task_id,
            accepted=True,
            message="Task accepted for processing",
            queue_position=len(self.tasks),
        )

    def GetDiagnosisResult(self, request, context):
        with self.lock:
            task = self.tasks.get(request.task_id)

        if task is None:
            return ultrasound_pb2.DiagnosisResultResponse(
                task_id=request.task_id,
                status="NOT_FOUND",
            )

        detections = []
        if task.detections:
            for d in task.detections:
                detections.append(ultrasound_pb2.BoundingBox(
                    x_min=d["x_min"],
                    y_min=d["y_min"],
                    x_max=d["x_max"],
                    y_max=d["y_max"],
                    label=d["label"],
                    confidence=d["confidence"],
                ))

        return ultrasound_pb2.DiagnosisResultResponse(
            task_id=task.task_id,
            status=task.status,
            model_type=task.model_type,
            confidence=task.confidence,
            result_json=json.dumps(task.result) if task.result else "",
            detections=detections,
        )

    def _run_inference(self, task: DiagnosisTask):
        try:
            with self.lock:
                task.status = "PROCESSING"

            logger.info(f"Processing task {task.task_id} with model {task.model_type}")

            # 模拟读取影像数据
            image_data = (task.image_path or "simulated_image_data").encode("utf-8")

            # 优先级影响排队等待（优先级越高等待越短）
            queue_delay = max(0.05, 0.6 - min(task.priority, 10) * 0.05)
            time.sleep(queue_delay)

            # 运行 AI 推理
            result = self.ai_model.predict(task.model_type, image_data)

            # 可选调用外部 LLM（千问 / DeepSeek / 豆包）补充临床解读
            llm_result = self._build_llm_result(task, result)
            result.setdefault("extra", {})["llm"] = llm_result
            result.setdefault("extra", {})["llm_provider"] = task.llm_provider

            with self.lock:
                task.status = "COMPLETED"
                task.confidence = result["confidence"]
                task.detections = result.get("detections", [])
                task.result = result

            logger.info(f"Task {task.task_id} completed (confidence={result['confidence']:.2f})")

        except Exception as e:
            with self.lock:
                task.status = "FAILED"
                task.result = {"error": str(e)}
            logger.error(f"Task {task.task_id} failed: {e}")

    @staticmethod
    def _normalize_provider(provider: str) -> str:
        val = (provider or "").strip().upper()
        if val in {"QWEN", "DEEPSEEK", "DOUBAO"}:
            return val
        return "NONE"

    def _build_llm_result(self, task: DiagnosisTask, result: dict) -> dict:
        provider = task.llm_provider
        if provider == "NONE":
            return {
                "enabled": False,
                "provider": "NONE",
                "summary": "LLM增强未启用",
            }

        prompt = self._build_llm_prompt(task, result)
        try:
            if provider == "QWEN":
                api_key = os.getenv("DASHSCOPE_API_KEY", "")
                model = os.getenv("QWEN_MODEL", "qwen-plus")
                base_url = os.getenv("QWEN_BASE_URL", "https://dashscope.aliyuncs.com/compatible-mode/v1")
                if not api_key:
                    return self._llm_missing_key(provider, "DASHSCOPE_API_KEY")
                out = self._chat_completion(base_url, api_key, model, prompt)
            elif provider == "DEEPSEEK":
                api_key = os.getenv("DEEPSEEK_API_KEY", "")
                model = os.getenv("DEEPSEEK_MODEL", "deepseek-chat")
                base_url = os.getenv("DEEPSEEK_BASE_URL", "https://api.deepseek.com/v1")
                if not api_key:
                    return self._llm_missing_key(provider, "DEEPSEEK_API_KEY")
                out = self._chat_completion(base_url, api_key, model, prompt)
            elif provider == "DOUBAO":
                api_key = os.getenv("ARK_API_KEY", "")
                model = os.getenv("DOUBAO_MODEL", "")
                base_url = os.getenv("ARK_BASE_URL", "https://ark.cn-beijing.volces.com/api/v3")
                if not api_key:
                    return self._llm_missing_key(provider, "ARK_API_KEY")
                if not model:
                    return {
                        "enabled": False,
                        "provider": provider,
                        "error": "missing model id",
                        "hint": "set DOUBAO_MODEL",
                    }
                out = self._chat_completion(base_url, api_key, model, prompt)
            else:
                return {
                    "enabled": False,
                    "provider": provider,
                    "error": "unsupported provider",
                }

            out["enabled"] = True
            out["provider"] = provider
            return out
        except Exception as exc:
            logger.warning("LLM call failed (%s): %s", provider, exc)
            return {
                "enabled": False,
                "provider": provider,
                "error": str(exc),
            }

    @staticmethod
    def _llm_missing_key(provider: str, env_name: str) -> dict:
        return {
            "enabled": False,
            "provider": provider,
            "error": "missing api key",
            "hint": f"set {env_name}",
        }

    @staticmethod
    def _build_llm_prompt(task: DiagnosisTask, result: dict) -> str:
        payload = {
            "task_id": task.task_id,
            "model_type": task.model_type,
            "priority": task.priority,
            "confidence": result.get("confidence", 0),
            "detections": result.get("detections", []),
            "extra": result.get("extra", {}),
        }
        return (
            "你是超声辅助诊断顾问。基于输入结果给出结构化总结，仅返回 JSON，不要返回 markdown。"
            "\n输出字段: risk_level(LOW/MEDIUM/HIGH), priority_recommendation(NORMAL/HIGH),"
            "summary, clinical_suggestion, caution。"
            "\n输入:\n" + json.dumps(payload, ensure_ascii=False)
        )

    def _chat_completion(self, base_url: str, api_key: str, model: str, prompt: str) -> dict:
        url = base_url.rstrip("/") + "/chat/completions"
        body = {
            "model": model,
            "messages": [
                {"role": "system", "content": "你是医疗AI助手。输出必须是合法JSON对象。"},
                {"role": "user", "content": prompt},
            ],
            "temperature": 0.2,
            "response_format": {"type": "json_object"},
        }

        req = urllib_request.Request(
            url,
            data=json.dumps(body).encode("utf-8"),
            headers={
                "Authorization": f"Bearer {api_key}",
                "Content-Type": "application/json",
            },
            method="POST",
        )

        try:
            with urllib_request.urlopen(req, timeout=20) as resp:
                raw = resp.read().decode("utf-8")
        except urllib_error.HTTPError as err:
            detail = err.read().decode("utf-8", errors="ignore")
            raise RuntimeError(f"http {err.code}: {detail}")

        data = json.loads(raw)
        content = data.get("choices", [{}])[0].get("message", {}).get("content", "{}")
        content = self._strip_code_fence(content)

        parsed = json.loads(content)
        if not isinstance(parsed, dict):
            raise RuntimeError("llm response is not a JSON object")
        return parsed

    @staticmethod
    def _strip_code_fence(content: str) -> str:
        text = (content or "").strip()
        if text.startswith("```"):
            lines = text.splitlines()
            if len(lines) >= 3 and lines[-1].strip().startswith("```"):
                return "\n".join(lines[1:-1]).strip()
        return text


def serve(port=50052):
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=10))
    ultrasound_pb2_grpc.add_DiagnosisServiceServicer_to_server(
        DiagnosisServicer(), server
    )
    server.add_insecure_port(f"[::]:{port}")
    server.start()
    logger.info(f"Python AI Diagnosis Service started on port {port}")

    try:
        server.wait_for_termination()
    except KeyboardInterrupt:
        server.stop(0)
        logger.info("Server stopped")


if __name__ == "__main__":
    serve()
